package repository

import (
	"errors"
	"slices"
	"testing"
	"time"

	"telebrain/application/inbox/command"
	"telebrain/domain/inbox"
	"telebrain/domain/memory"
)

// Feature: 習慣記憶的適用聊天
//
//	Scenario: 只有「習慣」記憶保有適用聊天：改標籤、清除範圍都清掉；維持標籤時保留
//	  Given 三筆限聊天 -100 的習慣
//	  When 分別改內容、改標籤、清除範圍
//	  Then 只有改內容的那筆還有範圍
func Test_Memory_KeepsTheHabitChatOnlyForAHabit(t *testing.T) {
	ctx, db, _ := adviceDatabase(t)
	memories := NewMemoryRepository(db)
	chat := int64(-100)
	var ids []int64
	for range 3 {
		id, err := memories.Insert(ctx, memory.Memory{Content: "c", Tag: memory.TagHabit, HabitChatID: &chat}, adviceNow)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	text, other, same := "新內容", "ProjectX", memory.TagHabit

	for index, changes := range []memory.Changes{{Content: &text, Tag: &same}, {Tag: &other}, {ClearHabitChat: true}} {
		if err := memories.UpdateFields(ctx, ids[index], changes, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	stored, err := memories.ListAll(ctx)
	var scoped []bool
	for _, one := range stored {
		scoped = append(scoped, one.HabitChatID != nil && *one.HabitChatID == chat)
	}
	if err != nil || !slices.Equal(scoped, []bool{true, false, false}) {
		t.Fatalf("err %v, scoped %v", err, scoped)
	}
}

// Feature: 「記下來」不能寫習慣
//
//	Scenario: 記成標籤「習慣」或覆寫一筆習慣記憶都被拒絕，建議與記憶原樣、沒有決定紀錄
//	  Given 一張建議與一筆習慣記憶
//	  When 記成「習慣」、以一般內容覆寫那筆習慣
//	  Then 兩次都回 memory.ErrHabit
//
// spectra-scenario: habit-learning / Agent tools cannot write habits
func Test_Habit_AnAdviceMemoCannotWriteHabits(t *testing.T) {
	fixture := newMemoFixture(t)
	id := fixture.sent(t, 1, fyiResultJSON)
	habit, err := fixture.memories.Insert(fixture.ctx, memory.Memory{Content: "原習慣", Tag: memory.TagHabit}, adviceNow)
	if err != nil {
		t.Fatal(err)
	}

	_, created := fixture.save.Handle(fixture.ctx, command.SaveMemoInput{AdviceID: id, Memo: inbox.AdviceMemo{Content: "偷塞", Tag: " 習慣 "}})
	_, replaced := fixture.save.Handle(fixture.ctx, command.SaveMemoInput{AdviceID: id, Memo: inbox.AdviceMemo{Content: "改掉", Tag: "ProjectX"}, ReplaceID: &habit})

	stored := fixture.stored(t)
	var records int64
	countErr := fixture.db.Raw(`SELECT count(*) FROM inbox_owner_decisions`).Scan(&records).Error
	if !errors.Is(created, memory.ErrHabit) || !errors.Is(replaced, memory.ErrHabit) || countErr != nil || records != 0 ||
		len(stored) != 1 || stored[0].Content != "原習慣" || statusOf(fixture.ctx, t, fixture.advice, id).DismissedAt != nil {
		t.Fatalf("errors %v %v, records %d, memories %+v", created, replaced, records, stored)
	}
}

// Feature: 採用取代提議
//
//	Scenario: 被取代的習慣刪掉後，沿用同一個 id 的較新習慣不會被改，提議改為新增
//	  Given 指向習慣 A 的取代提議；A 刪掉後新建的習慣 B 拿到 A 的 id
//	  When 採用該提議
//	  Then B 原樣；多一筆提議內容的習慣；提議不再指向任何習慣
//
// spectra-scenario: habit-learning / Replacing updates the habit
func Test_Habit_AdoptLeavesAMemoryThatReusedTheID(t *testing.T) {
	ctx, db, _ := adviceDatabase(t)
	memories, habits := NewMemoryRepository(db), NewInboxHabitRepository(db)
	insert := func(content string, at time.Time) int64 {
		id, err := memories.Insert(ctx, memory.Memory{Title: content, Content: content, Tag: memory.TagHabit}, at)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	replaced := insert("習慣 A", adviceNow.Add(-time.Hour))
	proposed, err := habits.Propose(ctx, []inbox.HabitSuggestion{{RunDate: "2026-11-22", Slot: 1, Text: "改寫 A", ReplacesMemoryID: &replaced}}, adviceNow)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := memories.Delete(ctx, replaced); err != nil {
		t.Fatal(err)
	}
	if reused := insert("習慣 B", adviceNow.Add(time.Hour)); reused != replaced {
		t.Fatalf("the new memory has id %d, not the deleted %d", reused, replaced)
	}

	err = habits.Adopt(ctx, proposed[0].ID, adviceNow.Add(2*time.Hour))

	stored, listErr := memories.ListAll(ctx)
	suggestion, readErr := habits.Suggestion(ctx, proposed[0].ID)
	if err != nil || listErr != nil || readErr != nil || len(stored) != 2 || stored[0].ID != replaced || stored[0].Content != "習慣 B" ||
		stored[1].Content != "改寫 A" || suggestion.Status != inbox.HabitAdopted || suggestion.ReplacesMemoryID != nil {
		t.Fatalf("errors %v %v %v, memories %+v, proposal %+v", err, listErr, readErr, stored, suggestion)
	}
}

// Feature: 習慣記憶的適用聊天
//
//	Scenario: 聊天名稱依監聽清單標籤、習慣提議、保留的建議取得；查不到的不列
//	  Given 三個聊天各有一種來源的名稱
//	  When 查四個聊天的名稱
//	  Then 清單標籤優先，查不到的不在結果裡
func Test_Habit_ChatTitles(t *testing.T) {
	ctx, db, _ := adviceDatabase(t)
	for _, statement := range []string{
		`INSERT INTO inbox_whitelist (chat_id, kind, label) VALUES (-1, 'group', '清單名')`,
		`INSERT INTO inbox_habit_proposals (run_date, slot, text, reason, chat_id, chat_title, created_at) VALUES
			('2026-11-22', 1, 'a', '', -1, '提議名一', '2026-11-22 21:00:00+08:00'), ('2026-11-22', 2, 'b', '', -2, '提議名二', '2026-11-22 21:00:00+08:00')`,
		`INSERT INTO inbox_advice_batches (source_chat_id, source_chat_title, input_snapshot, home_chat_id) VALUES (-3, '建議名', 's', 1)`,
	} {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}

	titles, err := NewInboxHabitRepository(db).ChatTitles(ctx, []int64{-1, -2, -3, -4})

	if err != nil || len(titles) != 3 || titles[-1] != "清單名" || titles[-2] != "提議名二" || titles[-3] != "建議名" {
		t.Fatalf("err %v, titles %v", err, titles)
	}
}
