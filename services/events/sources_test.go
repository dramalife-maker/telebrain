package events_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"telebrain/domain/event"
	runtimedomain "telebrain/domain/runtime"
	"telebrain/entity"
	"telebrain/environment"
	"telebrain/services/events"
)

type fakeStatus struct{ snapshot runtimedomain.Snapshot }

func (status *fakeStatus) Snapshot() runtimedomain.Snapshot { return status.snapshot }

// Feature: 控制台即時事件
//
//	Scenario: 執行狀態快照變化才改指紋，運行秒數不算（go-live-events-missing-topics: Every console topic has a publisher）
//	  Given 執行中的快照
//	  When 只有 uptime 增加，再改 mode、reason、settings_pending_apply
//	  Then uptime 不改變指紋；其餘三個欄位各自改變指紋
func Test_StatusSource_FingerprintIgnoresUptime(t *testing.T) {
	status := &fakeStatus{snapshot: runtimedomain.Snapshot{Mode: entity.ModeRunning, UptimeSeconds: 10}}
	fingerprint := events.StatusSource(status).Fingerprint
	ctx := context.Background()
	base := fingerprint(ctx)

	status.snapshot.UptimeSeconds = 11
	sameAfterUptime := fingerprint(ctx) == base
	status.snapshot.SettingsPendingApply = true
	pending := fingerprint(ctx)
	reason := "boom"
	status.snapshot.Reason = &reason
	withReason := fingerprint(ctx)
	status.snapshot.Mode = entity.ModeSetup
	setup := fingerprint(ctx)

	if !sameAfterUptime {
		t.Fatal("uptime changed the status fingerprint")
	}
	if pending == base || withReason == pending || setup == withReason {
		t.Fatalf("fingerprints did not change: %q %q %q %q", base, pending, withReason, setup)
	}
}

// Feature: 控制台即時事件
//
//	Scenario: GET /api/brain 回應變化才改指紋，失敗也是一種狀態（go-live-events-missing-topics: Every console topic has a publisher）
//	  Given 回應來源
//	  When 回應內容不變、改變、變成錯誤、錯誤內容改變
//	  Then 內容不變指紋不變；其餘每次都不同
func Test_BrainSource_FingerprintFollowsResponse(t *testing.T) {
	var response any = map[string]string{"agent": "claude-code"}
	var failure error
	fingerprint := events.BrainSource(func(context.Context) (any, error) { return response, failure }).Fingerprint
	ctx := context.Background()
	base := fingerprint(ctx)

	same := fingerprint(ctx) == base
	response = map[string]string{"agent": "codex"}
	changed := fingerprint(ctx)
	failure = errors.New("settings missing")
	failed := fingerprint(ctx)
	failure = errors.New("database locked")
	failedAgain := fingerprint(ctx)

	if !same {
		t.Fatal("an unchanged response changed the fingerprint")
	}
	if changed == base || failed == changed || failedAgain == failed {
		t.Fatalf("fingerprints did not change: %q %q %q %q", base, changed, failed, failedAgain)
	}
}

func appendToFile(t *testing.T, path, text string) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

// Feature: 控制台即時事件
//
//	Scenario: 最新紀錄檔的大小變化改變指紋（go-live-events-missing-topics: Every console topic has a publisher）
//	  Given 紀錄目錄不存在、存在但沒有紀錄檔、有一份紀錄檔
//	  When 對最新紀錄檔追加一行、出現日期更新的紀錄檔、出現不是紀錄檔的檔案
//	  Then 追加與換檔各改變指紋；沒有紀錄時指紋固定；非紀錄檔不影響
func Test_LogsSource_FingerprintFollowsNewestLog(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "logs")
	fingerprint := events.LogsSource(directory).Fingerprint
	ctx := context.Background()
	missing := fingerprint(ctx)
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	empty := fingerprint(ctx)
	older := filepath.Join(directory, environment.LogFilePrefix+"2026-11-24")
	newer := filepath.Join(directory, environment.LogFilePrefix+"2026-11-25")

	appendToFile(t, older, "first\n")
	withOlder := fingerprint(ctx)
	appendToFile(t, older, "second\n")
	grown := fingerprint(ctx)
	appendToFile(t, newer, "today\n")
	switched := fingerprint(ctx)
	appendToFile(t, filepath.Join(directory, "notes.txt"), "not a log\n")
	ignored := fingerprint(ctx)
	appendToFile(t, older, "late line in the older file\n")
	olderGrew := fingerprint(ctx)

	if missing != empty {
		t.Fatalf("a missing directory and an empty one differ: %q %q", missing, empty)
	}
	if withOlder == empty || grown == withOlder || switched == grown {
		t.Fatalf("fingerprints did not change: %q %q %q %q", empty, withOlder, grown, switched)
	}
	if ignored != switched || olderGrew != switched {
		t.Fatalf("a file that is not the newest log changed the fingerprint: %q %q %q", switched, ignored, olderGrew)
	}
	appendToFile(t, newer, "another\n")
	if fingerprint(ctx) == switched {
		t.Fatal("appending to the newest log did not change the fingerprint")
	}
}

// Feature: 控制台即時事件
//
//	Scenario: 清單狀態變化才改指紋（setup-wizard: First reply checks the item）
//	  Given 清單狀態來源
//	  When 內容不變、改變、讀取失敗
//	  Then 內容不變指紋不變，其餘不同；主題是 onboarding
func Test_OnboardingSource_FingerprintFollowsResponse(t *testing.T) {
	var response any = map[string]bool{"brain_replied": false}
	var failure error
	source := events.OnboardingSource(func(context.Context) (any, error) { return response, failure })
	ctx := context.Background()
	base := source.Fingerprint(ctx)

	same := source.Fingerprint(ctx)
	response = map[string]bool{"brain_replied": true}
	changed := source.Fingerprint(ctx)
	failure = errors.New("db")
	failed := source.Fingerprint(ctx)

	if source.Topic != "onboarding" || same != base || changed == base || failed == changed {
		t.Fatalf("topic %q: %q %q %q %q", source.Topic, base, same, changed, failed)
	}
}

// Feature: 控制台即時事件
//
//	Scenario: 有沒有新版改變時指紋跟著改（desktop-self-update: Update notice in the console）
//	  Given 沒有新版
//	  When 出現新版，之後又沒有
//	  Then 指紋改變後回到原值
func Test_UpdateSource_FingerprintFollowsAvailability(t *testing.T) {
	available := false
	source := events.UpdateSource(func(context.Context) bool { return available })
	base := source.Fingerprint(t.Context())

	available = true
	found := source.Fingerprint(t.Context())
	available = false
	gone := source.Fingerprint(t.Context())

	if source.Topic != event.TopicStatus || found == base || gone != base {
		t.Fatalf("topic %s, %q %q %q", source.Topic, base, found, gone)
	}
}
