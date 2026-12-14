package inbox_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/application/userclient/unit_test/fake"
	"telebrain/cmd/rdbms/migrate"
	"telebrain/database/repository"
	domain "telebrain/domain/inbox"
	"telebrain/domain/memory"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/inbox"

	"pkg/rdbms"

	"gorm.io/gorm"
)

const (
	habitOwner = int64(42)
	habitHome  = int64(-100777)
	habitTime  = `'2026-11-22 14:00:00+08:00'`
)

type habitScript struct {
	answer string
	err    error
	inputs []domain.HabitInput
}

func (script *habitScript) ProposeHabits(_ context.Context, input domain.HabitInput) (string, error) {
	script.inputs = append(script.inputs, input)
	return script.answer, script.err
}

type habitFixture struct {
	db       *gorm.DB
	repo     *repository.InboxHabitRepository
	memories *repository.MemoryRepository
	script   *habitScript
	chat     *adviceChat
	config   settingsdomain.Config
	runner   *inbox.HabitRunner
	now      time.Time
}

func newHabitFixture(t *testing.T) *habitFixture {
	t.Helper()
	db, err := rdbms.Open(t.Context(), filepath.Join(t.TempDir(), "habits.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(t.Context(), db, io.Discard); err != nil {
		t.Fatal(err)
	}
	config := settingsdomain.NewFirstRunConfig()
	config.Chat.GroupID, config.Chat.AdminID = habitHome, habitOwner
	config.Features.HabitLearning = true
	fixture := &habitFixture{
		db: db, repo: repository.NewInboxHabitRepository(db), memories: repository.NewMemoryRepository(db),
		script: &habitScript{answer: `{"habits":[]}`}, chat: &adviceChat{}, config: config, now: at("2026-11-22 21:01:00"),
	}
	fixture.runner = &inbox.HabitRunner{
		Repo: fixture.repo, Analyzer: fixture.script, Publisher: &todofake.Publisher{},
		Settings: &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}},
		Now:      func() time.Time { return fixture.now },
	}
	fixture.runner.Attach(fixture.chat)
	return fixture
}

func (fixture *habitFixture) exec(t *testing.T, statement string, arguments ...any) {
	t.Helper()
	if err := fixture.db.Exec(statement, arguments...).Error; err != nil {
		t.Fatal(err)
	}
}

// decided records count dismissals marked not needed, made on the day of the fixture clock in chat -100.
func (fixture *habitFixture) decided(t *testing.T, count int) {
	t.Helper()
	for range count {
		fixture.record(t, "dismiss", `{"reason":"not_needed"}`)
	}
}

// record writes one decision with detail (empty for NULL) made on the day of the fixture clock in chat -100.
func (fixture *habitFixture) record(t *testing.T, action, detail string) {
	t.Helper()
	var stored any
	if detail != "" {
		stored = detail
	}
	fixture.exec(t, `INSERT INTO inbox_owner_decisions (source_chat_id, source_chat_title, action, detail, created_at)
		VALUES (-100, '客服群', ?, ?, `+habitTime+`)`, action, stored)
}

func (fixture *habitFixture) tick(t *testing.T) error {
	t.Helper()
	return fixture.runner.Tick(t.Context(), fixture.config)
}

func (fixture *habitFixture) statuses(t *testing.T) []string {
	t.Helper()
	var statuses []string
	if err := fixture.db.Raw(`SELECT status FROM inbox_habit_proposals ORDER BY id`).Scan(&statuses).Error; err != nil {
		t.Fatal(err)
	}
	return statuses
}

func (fixture *habitFixture) habits(t *testing.T) []memory.Memory {
	t.Helper()
	memories, err := fixture.memories.ListAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return memories
}

// press presses the button data on the message as user and returns the answer shown.
func (fixture *habitFixture) press(t *testing.T, data string, user, message int64) string {
	t.Helper()
	bot := &botFake{}
	query := pressQuery(data, user)
	query.Message.MessageID = message
	(&inbox.Buttons{Habits: fixture.runner}).Handle(t.Context(), bot, twoUserAllowlist, query)
	if len(bot.answers) != 1 {
		t.Fatalf("answers %v", bot.answers)
	}
	return bot.answers[0]
}

// proposed runs the day with the analyzer answering answer and returns the id of the message it sent.
func (fixture *habitFixture) proposed(t *testing.T, answer string) int64 {
	t.Helper()
	fixture.decided(t, 1)
	fixture.script.answer = answer
	if err := fixture.tick(t); err != nil || len(fixture.chat.sent) != 1 {
		t.Fatalf("tick %v, sent %d", err, len(fixture.chat.sent))
	}
	return fixture.chat.sent[0].id
}

const (
	threeHabits = `{"habits":[{"text":"打卡、早安、收到這類訊息不用建卡","reason":"今天略過 4 次","chat_id":null,"replaces":null},
		{"text":"回覆用簡短口語","reason":"改短了草稿","chat_id":-100,"replaces":null},
		{"text":"報價詢問一律要處理","reason":"改分類 2 次","chat_id":null,"replaces":null}]}`
	oneHabit = `{"habits":[{"text":"打卡、早安、收到這類訊息不用建卡","reason":"今天略過 4 次","chat_id":null,"replaces":null}]}`
)

func buttonTexts(notice sentNotice) []string {
	var texts []string
	for _, row := range notice.keyboard.InlineKeyboard {
		for _, button := range row {
			texts = append(texts, button.Text)
		}
	}
	return texts
}

// Feature: 每天整理習慣
//
//	Scenario: 21:00 後把 3 條提議發到主場，同一天不再跑
//	  Given 功能開著、今天有 6 筆決定紀錄
//	  When 20:59、21:01、21:30 各跑一次
//	  Then 只有 21:01 分析並發出一則訊息，列出 3 條的範圍與理由、6 顆按鈕
//
// spectra-scenario: habit-learning / Proposals are sent at 21:00
func Test_Habits_ProposalsAreSentOnceAfterNine(t *testing.T) {
	fixture := newHabitFixture(t)
	fixture.decided(t, 6)
	fixture.script.answer = threeHabits

	fixture.now = at("2026-11-22 20:59:00")
	early := fixture.tick(t)
	sentEarly := len(fixture.chat.sent)
	fixture.now = at("2026-11-22 21:01:00")
	due := fixture.tick(t)
	fixture.now = at("2026-11-22 21:30:00")
	again := fixture.tick(t)

	if early != nil || due != nil || again != nil || sentEarly != 0 || len(fixture.chat.sent) != 1 || len(fixture.script.inputs) != 1 ||
		len(fixture.script.inputs[0].Decisions) != 6 {
		t.Fatalf("errors %v %v %v, early %d, sent %d, runs %d", early, due, again, sentEarly, len(fixture.chat.sent), len(fixture.script.inputs))
	}
	notice := fixture.chat.sent[0]
	for _, want := range []string{"今天學到的習慣（3 條，請確認）", "1. 打卡、早安、收到這類訊息不用建卡〔全部〕", "今天略過 4 次", "2. 回覆用簡短口語〔客服群〕", "改分類 2 次"} {
		if !strings.Contains(notice.text, want) {
			t.Errorf("the message lacks %q: %s", want, notice.text)
		}
	}
	wantButtons := []string{"✅ 採用 1", "✖ 不要 1", "✅ 採用 2", "✖ 不要 2", "✅ 採用 3", "✖ 不要 3"}
	if notice.chatID != habitHome || !slices.Equal(buttonTexts(notice), wantButtons) {
		t.Fatalf("chat %d, buttons %v", notice.chatID, buttonTexts(notice))
	}
}

// Feature: 每天整理習慣
//
//	Scenario: 沒有紀錄的日子不分析也不發訊息；功能關閉時什麼都不做
//	  Given 今天沒有決定紀錄
//	  When 21:00 後跑一次，再以關閉的功能跑一次
//	  Then 沒有分析、沒有訊息
//
// spectra-scenario: habit-learning / Quiet day sends nothing
func Test_Habits_AQuietDaySendsNothing(t *testing.T) {
	fixture := newHabitFixture(t)
	fixture.exec(t, `INSERT INTO inbox_owner_decisions (source_chat_id, action, created_at) VALUES (-100, 'dismiss', '2026-11-21 23:59:00+08:00')`)

	quiet := fixture.tick(t)
	fixture.config.Features.HabitLearning = false
	fixture.now = at("2026-11-23 21:01:00")
	fixture.decided(t, 1)
	off := fixture.tick(t)

	date, err := fixture.repo.RunDate(t.Context())
	if quiet != nil || off != nil || err != nil || date != "2026-11-22" || len(fixture.script.inputs) != 0 || len(fixture.chat.sent) != 0 {
		t.Fatalf("errors %v %v %v, run date %q, runs %d, sent %d", quiet, off, err, date, len(fixture.script.inputs), len(fixture.chat.sent))
	}
}

// Feature: 每天整理習慣
//
//	Scenario: 昨天沒按的提議在今天開始時過期，舊訊息的按鈕拿掉，再按沒有作用
//	  Given 昨天發出的 1 條提議還沒按
//	  When 今天 21:00 後跑一次，再按昨天的採用
//	  Then 提議是 expired、舊訊息改寫且沒有按鈕、回「已處理」、沒有記憶
//
// spectra-scenario: habit-learning / Unanswered proposals expire the next day
func Test_Habits_UnansweredProposalsExpire(t *testing.T) {
	fixture := newHabitFixture(t)
	message := fixture.proposed(t, oneHabit)
	id := fixture.chat.sent[0].keyboard.InlineKeyboard[0][0].CallbackData

	fixture.now = at("2026-11-23 21:01:00")
	err := fixture.tick(t)
	answer := fixture.press(t, id, habitOwner, message)

	if err != nil || len(fixture.chat.edits) != 1 || fixture.chat.edits[0].id != message || len(buttonTexts(fixture.chat.edits[0])) != 0 ||
		!strings.Contains(fixture.chat.edits[0].text, "已過期") || answer != "已處理" || !slices.Equal(fixture.statuses(t), []string{"expired"}) ||
		len(fixture.habits(t)) != 0 {
		t.Fatalf("err %v, edits %+v, answer %q, statuses %v", err, fixture.chat.edits, answer, fixture.statuses(t))
	}
}

// Feature: 每天整理習慣
//
//	Scenario: 輸入帶已採用與 30 天內拒絕過的內容；分析失敗或回覆看不懂時不重試
//	  Given 一條已採用習慣、一條拒絕過與一條很久以前拒絕的提議
//	  When 分析回覆不是 JSON，之後再跑一次
//	  Then 錯誤回報一次、第二次不跑、沒有訊息
func Test_Habits_UnreadableAnswerIsNotRetried(t *testing.T) {
	fixture := newHabitFixture(t)
	fixture.decided(t, 1)
	fixture.exec(t, `INSERT INTO memories (content, tag, created_at, updated_at) VALUES ('舊習慣', ?, `+habitTime+`, `+habitTime+`)`, memory.TagHabit)
	fixture.exec(t, `INSERT INTO inbox_habit_proposals (run_date, slot, text, reason, status, decided_at, created_at) VALUES
		('2026-11-01', 1, '最近拒絕的', '', 'rejected', '2026-11-01 22:00:00+08:00', '2026-11-01 21:00:00+08:00'),
		('2026-10-01', 1, '很久以前拒絕的', '', 'rejected', '2026-10-01 22:00:00+08:00', '2026-10-01 21:00:00+08:00')`)
	fixture.script.answer = "抱歉，我不知道"

	first := fixture.tick(t)
	second := fixture.tick(t)

	if first == nil || second != nil || len(fixture.script.inputs) != 1 || len(fixture.chat.sent) != 0 {
		t.Fatalf("errors %v %v, runs %d, sent %d", first, second, len(fixture.script.inputs), len(fixture.chat.sent))
	}
	input := fixture.script.inputs[0]
	if len(input.Adopted) != 1 || input.Adopted[0].Text != "舊習慣" || !slices.Equal(input.Rejected, []string{"最近拒絕的"}) {
		t.Fatalf("input %+v", input)
	}
}

// Feature: 擁有者逐條確認習慣
//
//	Scenario: 按採用存成「習慣」記憶，訊息改寫、那條的按鈕消失；按不要記為拒絕
//	  Given 發出的 3 條提議
//	  When 擁有者按採用 1、不要 3
//	  Then 有一筆沒有範圍限制的習慣記憶；訊息顯示已採用與不要，只剩第 2 條的按鈕
//
// spectra-scenario: habit-learning / Adopting stores a habit
func Test_Habits_AdoptAndReject(t *testing.T) {
	fixture := newHabitFixture(t)
	message := fixture.proposed(t, threeHabits)
	keyboard := fixture.chat.sent[0].keyboard.InlineKeyboard

	adopted := fixture.press(t, keyboard[0][0].CallbackData, habitOwner, message)
	rejected := fixture.press(t, keyboard[2][1].CallbackData, habitOwner, message)

	habits := fixture.habits(t)
	if adopted != "已採用" || rejected != "已記下，30 天內不再提" || len(habits) != 1 || habits[0].Tag != memory.TagHabit ||
		habits[0].Title != "打卡、早安、收到這類訊息不用建卡" || habits[0].Content != "打卡、早安、收到這類訊息不用建卡（理由：今天略過 4 次）" ||
		habits[0].HabitChatID != nil || !habits[0].IsGlobal() || !slices.Equal(fixture.statuses(t), []string{"adopted", "pending", "rejected"}) {
		t.Fatalf("answers %q %q, habits %+v, statuses %v", adopted, rejected, habits, fixture.statuses(t))
	}
	last := fixture.chat.edits[len(fixture.chat.edits)-1]
	for _, want := range []string{"1. ✅ 已採用：打卡、早安、收到這類訊息不用建卡", "2. 回覆用簡短口語〔客服群〕", "3. ✖ 不要：報價詢問一律要處理（30 天內不再提）"} {
		if !strings.Contains(last.text, want) {
			t.Errorf("the message lacks %q: %s", want, last.text)
		}
	}
	if last.id != message || !slices.Equal(buttonTexts(last), []string{"✅ 採用 2", "✖ 不要 2"}) {
		t.Fatalf("edit %d buttons %v", last.id, buttonTexts(last))
	}
}

// Feature: 擁有者逐條確認習慣
//
//	Scenario: 修改既有習慣時更新那筆記憶；那筆被刪掉時改為新增
//	  Given 已採用的習慣第 2 條是記憶 40
//	  When 採用取代第 2 條、範圍 -100 的提議
//	  Then 記憶 40 是新的標題與範圍，訊息顯示已修改第 2 條
//
// spectra-scenario: habit-learning / Replacing updates the habit
func Test_Habits_ReplacingUpdatesTheHabit(t *testing.T) {
	for _, deleted := range []bool{false, true} {
		fixture := newHabitFixture(t)
		fixture.exec(t, `INSERT INTO memories (id, content, title, tag, created_at, updated_at) VALUES
			(39, '第一條', '第一條', ?, `+habitTime+`, `+habitTime+`), (40, '第二條', '第二條', ?, `+habitTime+`, `+habitTime+`)`, memory.TagHabit, memory.TagHabit)
		message := fixture.proposed(t, `{"habits":[{"text":"新的第二條","reason":"","chat_id":-100,"replaces":2}]}`)
		if !strings.Contains(fixture.chat.sent[0].text, "1. 修改第 2 條：新的第二條〔客服群〕") {
			t.Fatalf("message %s", fixture.chat.sent[0].text)
		}
		if deleted {
			fixture.exec(t, `DELETE FROM memories WHERE id = 40`)
		}

		answer := fixture.press(t, fixture.chat.sent[0].keyboard.InlineKeyboard[0][0].CallbackData, habitOwner, message)

		habits := fixture.habits(t)
		updated := habits[len(habits)-1]
		wantText := "✅ 已修改第 2 條：新的第二條"
		if deleted {
			wantText = "✅ 已採用：新的第二條"
		}
		if answer != "已採用" || len(habits) != 2 || updated.Title != "新的第二條" || updated.Content != "新的第二條" ||
			updated.HabitChatID == nil || *updated.HabitChatID != -100 || (!deleted && updated.ID != 40) ||
			!strings.Contains(fixture.chat.edits[0].text, wantText) {
			t.Fatalf("deleted %v: answer %q, habits %+v, edit %s", deleted, answer, habits, fixture.chat.edits[0].text)
		}
	}
}

// Feature: 擁有者逐條確認習慣
//
//	Scenario: 別人按、在別的訊息上按都沒有作用；按過的再按回「已處理」
//	  Given 發出的 1 條提議
//	  When 另一人按採用、擁有者在別的訊息上按、擁有者按兩次
//	  Then 前兩次什麼都不改，第三次採用，第四次回「已處理」，記憶只有一筆
//
// spectra-scenario: habit-learning / Someone else cannot press
func Test_Habits_OnlyTheOwnerOnTheMessageOfTheProposal(t *testing.T) {
	fixture := newHabitFixture(t)
	message := fixture.proposed(t, oneHabit)
	data := fixture.chat.sent[0].keyboard.InlineKeyboard[0][0].CallbackData

	other := fixture.press(t, data, 43, message)
	elsewhere := fixture.press(t, data, habitOwner, message+1)
	untouched := fmt.Sprint(fixture.statuses(t), len(fixture.habits(t)), len(fixture.chat.edits))
	first := fixture.press(t, data, habitOwner, message)
	second := fixture.press(t, data, habitOwner, message)

	if other != "你沒有權限操作這個按鈕" || elsewhere != "這個按鈕已失效" || untouched != "[pending] 0 0" ||
		first != "已採用" || second != "已處理" || len(fixture.habits(t)) != 1 {
		t.Fatalf("answers %q %q %q %q, before the owner %s, habits %d", other, elsewhere, first, second, untouched, len(fixture.habits(t)))
	}
}

// Feature: 擁有者逐條確認習慣
//
//	Scenario: 記憶滿了採用不了，提議維持待定
//	  Given 全域記憶已有 100 筆
//	  When 擁有者按採用
//	  Then 回「記憶已滿，請先整理」、提議仍是 pending、訊息沒改
func Test_Habits_AFullMemoryKeepsTheProposalPending(t *testing.T) {
	fixture := newHabitFixture(t)
	message := fixture.proposed(t, oneHabit)
	for index := range memory.MaxCount {
		fixture.exec(t, `INSERT INTO memories (content, created_at, updated_at) VALUES (?, `+habitTime+`, `+habitTime+`)`, fmt.Sprint("記憶", index))
	}

	answer := fixture.press(t, fixture.chat.sent[0].keyboard.InlineKeyboard[0][0].CallbackData, habitOwner, message)

	if answer != "記憶已滿，請先整理" || !slices.Equal(fixture.statuses(t), []string{"pending"}) || len(fixture.chat.edits) != 0 || len(fixture.habits(t)) != memory.MaxCount {
		t.Fatalf("answer %q, statuses %v, edits %d", answer, fixture.statuses(t), len(fixture.chat.edits))
	}
}

// Feature: 每天整理習慣
//
//	Scenario: 發訊息失敗時提議留著待定，下次整理時過期
//	  Given 發送會失敗的 bot
//	  When 今天跑一次，明天再跑一次
//	  Then 今天回報錯誤、提議 pending；明天過期
func Test_Habits_AFailedSendExpiresTheNextDay(t *testing.T) {
	fixture := newHabitFixture(t)
	fixture.decided(t, 1)
	fixture.script.answer = oneHabit
	fixture.chat.failure = errors.New("telegram unavailable")

	first := fixture.tick(t)
	pending := fixture.statuses(t)
	fixture.now = at("2026-11-23 21:01:00")
	next := fixture.tick(t)

	if first == nil || next != nil || !slices.Equal(pending, []string{"pending"}) || !slices.Equal(fixture.statuses(t), []string{"expired"}) || len(fixture.chat.edits) != 0 {
		t.Fatalf("errors %v %v, before %v, after %v", first, next, pending, fixture.statuses(t))
	}
}

// Feature: 每天整理習慣
//
//	Scenario: inbox 的一步在 21:00 後跑習慣整理
//	  Given 開著功能、有一筆今天的紀錄
//	  When 在 21:01 跑一步
//	  Then 發出一則提議
//
// spectra-scenario: habit-learning / Proposals are sent at 21:00
func Test_Service_Step_RunsTheHabitsAfterNine(t *testing.T) {
	fixture := newHabitFixture(t)
	digest := newDigest(t)
	digest.settings.Result.Config = fixture.config
	digest.now = fixture.now
	fixture.runner.Now = func() time.Time { return digest.now }
	fixture.decided(t, 1)
	fixture.script.answer = oneHabit
	service := &inbox.Service{Digest: digest.digest, Root: digest.root, State: digest.repository, Habits: fixture.runner}

	service.Step(t.Context())
	service.Step(t.Context())

	if len(fixture.chat.sent) != 1 || len(fixture.script.inputs) != 1 {
		t.Fatalf("sent %d, runs %d", len(fixture.chat.sent), len(fixture.script.inputs))
	}
}

// Feature: 每天整理習慣
//
//	Scenario: 標為已處理的略過不進每日整理，不需要的略過與加入待辦照常進
//	  Given 功能開著，今天有一筆已處理的略過、一筆不需要的略過、一筆加入待辦
//	  When 21:00 後跑一次
//	  Then 分析輸入只有不需要的略過與加入待辦兩筆
//
// spectra-scenario: habit-learning / Handled dismissals are not analysed
func Test_Habits_HandledDismissalsAreNotAnalysed(t *testing.T) {
	fixture := newHabitFixture(t)
	fixture.record(t, "dismiss", `{"reason":"handled"}`)
	fixture.record(t, "dismiss", `{"reason":"not_needed"}`)
	fixture.record(t, "todo", `{"ref":"12"}`)

	err := fixture.tick(t)

	if err != nil || len(fixture.script.inputs) != 1 {
		t.Fatalf("tick %v, runs %d", err, len(fixture.script.inputs))
	}
	var got []string
	for _, decision := range fixture.script.inputs[0].Decisions {
		got = append(got, string(decision.Action)+" "+*decision.Detail)
	}
	if !slices.Equal(got, []string{`dismiss {"reason":"not_needed"}`, `todo {"ref":"12"}`}) {
		t.Fatalf("decisions %v", got)
	}
}

// Feature: 每天整理習慣
//
//	Scenario: 只有已處理或原因不明的略過、還原的日子不分析也不發訊息
//	  Given 功能開著，今天有三筆已處理的略過、一筆原因不明的略過與一筆原因不明的還原
//	  When 21:00 後跑一次
//	  Then 沒有分析、沒有訊息
//
// spectra-scenario: habit-learning / Only handled dismissals is a quiet day
// spectra-scenario: habit-learning / Old dismissals are not analysed
func Test_Habits_OnlyHandledOrUnknownDismissalsIsAQuietDay(t *testing.T) {
	fixture := newHabitFixture(t)
	for range 3 {
		fixture.record(t, "dismiss", `{"reason":"handled"}`)
	}
	fixture.record(t, "dismiss", "")
	fixture.record(t, "restore", "")

	err := fixture.tick(t)

	if err != nil || len(fixture.script.inputs) != 0 || len(fixture.chat.sent) != 0 {
		t.Fatalf("tick %v, runs %d, sent %d", err, len(fixture.script.inputs), len(fixture.chat.sent))
	}
}
