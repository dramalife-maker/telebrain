package command_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"telebrain/application/schedule/command"
	settingsdomain "telebrain/domain/settings"
)

type seedFlagFake struct {
	seeded   bool
	readErr  error
	writeErr error
}

func (flag *seedFlagFake) Seeded(context.Context) (bool, error) { return flag.seeded, flag.readErr }
func (flag *seedFlagFake) MarkSeeded(context.Context) error {
	if flag.writeErr != nil {
		return flag.writeErr
	}
	flag.seeded = true
	return nil
}

// feedConfig is a configured installation whose home chat is 1001.
func feedConfig() settingsdomain.Config {
	config := settingsdomain.NewFirstRunConfig()
	config.Chat.GroupID = 1001
	config.Brain.Agent = "fake"
	return config
}

func (f *fixture) seeder(flag *seedFlagFake) *command.SeedInterestFeed {
	return command.NewSeedInterestFeed(flag, f.create())
}

// Feature: 預設排程「興趣動態」
//
//	Scenario: 設定完成、還沒建立過時，啟動完成後建立一條每天 08:30 的 agent 排程送到主聊天，旗標設為 true；再檢查一次不重複建立
//	  Given 主聊天 1001、主對話 agent 為 fake、旗標為 false
//	  When 檢查兩次
//	  Then 只有一條啟用中的「興趣動態」：agent、cron 30 8 * * *、重複、personal、聊天 1001、agent fake；旗標為 true
//
// spectra-scenario: schedule-management / Created once after setup
func Test_SeedInterestFeed_CreatesTheScheduleOnce(t *testing.T) {
	f := newFixture()
	flag := &seedFlagFake{}

	first := f.seeder(flag).Handle(t.Context(), feedConfig())
	second := f.seeder(flag).Handle(t.Context(), feedConfig())

	rows, _ := f.repository.List(t.Context())
	if first != nil || second != nil || len(rows) != 1 || !flag.seeded {
		t.Fatalf("errors %v %v, rows %+v, seeded %v", first, second, rows, flag.seeded)
	}
	row := rows[0]
	if row.Title != "興趣動態" || row.Kind != "agent" || row.Cron != "30 8 * * *" || !row.IsRecurring || row.Sphere != "personal" || row.ChatID != 1001 || row.ThreadID != nil ||
		row.AgentType == nil || *row.AgentType != "fake" || row.AgentModel != nil || row.Status != "active" || row.IsPaused() {
		t.Fatalf("row %+v", row)
	}
	for _, want := range []string{"memory_list", "網路搜尋", "來源連結", "今天沒有值得看的動態", "不誇大"} {
		if !strings.Contains(row.Prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, row.Prompt)
		}
	}
}

// Feature: 預設排程「興趣動態」
//
//	Scenario: 主聊天有話題時，排程送到同一個話題
//	  Given 主聊天 1001 的話題 77
//	  When 檢查
//	  Then 排程的話題是 77
//
// spectra-scenario: schedule-management / Created once after setup
func Test_SeedInterestFeed_SendsToTheHomeThread(t *testing.T) {
	f := newFixture()
	config := feedConfig()
	thread := int64(77)
	config.Chat.HomeThreadID = &thread

	err := f.seeder(&seedFlagFake{}).Handle(t.Context(), config)

	rows, _ := f.repository.List(t.Context())
	if err != nil || len(rows) != 1 || rows[0].ThreadID == nil || *rows[0].ThreadID != 77 {
		t.Fatalf("err %v, rows %+v", err, rows)
	}
}

// Feature: 預設排程「興趣動態」
//
//	Scenario: 旗標已是 true 時不再建立：排程被刪除、被取消或被暫停之後都一樣
//	  Given 已建立過（旗標 true），之後排程被刪除；另一次是排程被暫停
//	  When 再檢查（模擬重啟或套用設定）
//	  Then 刪除後沒有排程；暫停的排程仍是原來那一條，沒有新增
//
// spectra-scenario: schedule-management / Deleted schedule is not recreated
func Test_SeedInterestFeed_DoesNotRecreateAfterTheOwnerRemovedOrPausedIt(t *testing.T) {
	f := newFixture()
	flag := &seedFlagFake{}
	if err := f.seeder(flag).Handle(t.Context(), feedConfig()); err != nil {
		t.Fatal(err)
	}
	rows, _ := f.repository.List(t.Context())
	if _, err := f.repository.Pause(t.Context(), rows[0].ID, f.now); err != nil {
		t.Fatal(err)
	}

	pausedErr := f.seeder(flag).Handle(t.Context(), feedConfig())
	afterPause, _ := f.repository.List(t.Context())
	if _, err := f.repository.Delete(t.Context(), rows[0].ID); err != nil {
		t.Fatal(err)
	}
	deletedErr := f.seeder(flag).Handle(t.Context(), feedConfig())
	afterDelete, _ := f.repository.List(t.Context())

	if pausedErr != nil || deletedErr != nil || len(afterPause) != 1 || !afterPause[0].IsPaused() || len(afterDelete) != 0 || !flag.seeded {
		t.Fatalf("errors %v %v, after pause %+v, after delete %+v, seeded %v", pausedErr, deletedErr, afterPause, afterDelete, flag.seeded)
	}
}

// Feature: 預設排程「興趣動態」
//
//	Scenario: 還沒有主聊天目的地（首次設定未完成）時不建立，旗標維持 false
//	  Given 主聊天為 0
//	  When 檢查
//	  Then 沒有排程、旗標 false、沒有錯誤
//
// spectra-scenario: schedule-management / No destination yet
func Test_SeedInterestFeed_WaitsForADestination(t *testing.T) {
	f := newFixture()
	flag := &seedFlagFake{}
	config := feedConfig()
	config.Chat.GroupID = 0

	err := f.seeder(flag).Handle(t.Context(), config)

	rows, _ := f.repository.List(t.Context())
	if err != nil || len(rows) != 0 || flag.seeded {
		t.Fatalf("err %v, rows %+v, seeded %v", err, rows, flag.seeded)
	}
}

// Feature: 預設排程「興趣動態」
//
//	Scenario: 建立失敗時回錯誤、旗標維持 false，下次檢查再試；旗標讀不到時不建立
//	  Given 儲存會失敗；之後恢復；另一次旗標讀取失敗
//	  When 檢查三次
//	  Then 第一次回錯誤且旗標仍 false；恢復後建立一條且旗標 true；旗標讀不到時不建立也回錯誤
//
// spectra-scenario: schedule-management / Created once after setup
func Test_SeedInterestFeed_FailureKeepsTheFlagOffAndRetries(t *testing.T) {
	f := newFixture()
	flag := &seedFlagFake{}
	f.repository.FailWith = errors.New("database is locked")

	failed := f.seeder(flag).Handle(t.Context(), feedConfig())
	seededAfterFailure := flag.seeded
	f.repository.FailWith = nil
	retried := f.seeder(flag).Handle(t.Context(), feedConfig())
	rows, _ := f.repository.List(t.Context())

	unreadable := &seedFlagFake{readErr: errors.New("database is locked")}
	other := newFixture()
	unreadableErr := other.seeder(unreadable).Handle(t.Context(), feedConfig())
	otherRows, _ := other.repository.List(t.Context())

	if failed == nil || seededAfterFailure || retried != nil || len(rows) != 1 || !flag.seeded || unreadableErr == nil || len(otherRows) != 0 {
		t.Fatalf("failed %v, seeded after failure %v, retried %v, rows %+v, seeded %v, unreadable %v, rows %+v", failed, seededAfterFailure, retried, rows, flag.seeded, unreadableErr, otherRows)
	}
}
