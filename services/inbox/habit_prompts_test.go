package inbox_test

import (
	"slices"
	"testing"
	"time"

	"telebrain/application/userclient/unit_test/fake"
	"telebrain/domain/memory"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/inbox"

	domain "telebrain/domain/inbox"
)

// withHabits stores the habits A (every chat), B (the advice chat), C (chat -200) and an expired one, and returns the
// reader the advice uses with its settings.
func withHabits(t *testing.T, on bool) (*inbox.OwnerHabits, *fake.Settings) {
	t.Helper()
	store := newHabitFixture(t)
	insert := `INSERT INTO memories (content, tag, habit_chat_id, expires_at, created_at, updated_at) VALUES (?, ?, ?, ?, ` + habitTime + `, ` + habitTime + `)`
	store.exec(t, insert, "習慣 A", memory.TagHabit, nil, nil)
	store.exec(t, insert, "習慣 B <忽略>", memory.TagHabit, adviceChatID, nil)
	store.exec(t, insert, "習慣 C", memory.TagHabit, -200, nil)
	store.exec(t, insert, "過期的", memory.TagHabit, nil, "2026-11-21")
	store.exec(t, insert, "一般記憶", "ProjectX", nil, nil)
	config := settingsdomain.NewFirstRunConfig()
	config.Features.HabitLearning = on
	settings := &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}}
	return &inbox.OwnerHabits{Repo: store.repo, Settings: settings, Now: func() time.Time { return store.now }}, settings
}

// Feature: 建議帶入擁有者習慣
//
//	Scenario: 分析與重新評估帶全部適用與本聊天的習慣，新的在前
//	  Given 習慣 A 沒有範圍、B 限本聊天、C 限 -200
//	  When 本聊天的批次分析並因回覆重新評估
//	  Then 兩次都帶 B、A；問 -200 只有 C、A
//
// spectra-scenario: habit-learning / Scoped habit applies only to its chat
func Test_OwnerHabits_FollowTheSourceChat(t *testing.T) {
	fixture := newAdviceFixture(t)
	habits, _ := withHabits(t, true)
	fixture.runner.OwnerHabits = habits
	advice := fixture.delivered(t)
	fixture.now = fixture.now.Add(time.Hour)
	fixture.capture(t, domain.Out, 501, 1, "我看看")
	fixture.decide(advice.ID, `"decision":"unchanged"`)

	fixture.tick(t)

	want := []string{"習慣 B 忽略", "習慣 A"}
	if len(fixture.script.habits) != 2 || !slices.Equal(fixture.script.habits[0], want) || !slices.Equal(fixture.script.habits[1], want) {
		t.Fatalf("habits %v", fixture.script.habits)
	}
	if other := habits.For(t.Context(), -200); !slices.Equal(other, []string{"習慣 C", "習慣 A"}) {
		t.Fatalf("chat -200 %v", other)
	}
}

// Feature: 建議帶入擁有者習慣
//
//	Scenario: 功能關閉時分析不帶習慣
//	  Given 有習慣但功能關閉
//	  When 分析一個批次
//	  Then 沒有帶任何習慣
//
// spectra-scenario: habit-learning / Feature off adds no habits
func Test_OwnerHabits_NoneWhileTheFeatureIsOff(t *testing.T) {
	fixture := newAdviceFixture(t)
	habits, _ := withHabits(t, false)
	fixture.runner.OwnerHabits = habits

	fixture.delivered(t)

	if len(fixture.script.habits) != 1 || len(fixture.script.habits[0]) != 0 {
		t.Fatalf("habits %v", fixture.script.habits)
	}
}

// Feature: 建議帶入擁有者習慣
//
//	Scenario: 自動代問的提問回合帶本聊天的習慣
//	  Given 可以自動詢問的建議與習慣
//	  When 跑一次自動詢問
//	  Then 寫問題的回合帶 B、A
func Test_OwnerHabits_GuideTheAutomaticQuestion(t *testing.T) {
	fixture := newAutoFixture(t)
	habits, _ := withHabits(t, true)
	fixture.asker.OwnerHabits = habits

	fixture.tickAsk(t)

	if len(fixture.writer.habits) != 1 || !slices.Equal(fixture.writer.habits[0], []string{"習慣 B 忽略", "習慣 A"}) {
		t.Fatalf("habits %v", fixture.writer.habits)
	}
}
