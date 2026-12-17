package events_test

import (
	"context"
	"io"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/database/repository"
	"telebrain/domain/event"
	"telebrain/domain/inbox"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/events"

	"pkg/rdbms"
	"pkg/taipei"

	"gorm.io/gorm"
)

var publishNow = time.Date(2026, 11, 25, 12, 0, 0, 0, taipei.Location)

// publishingDatabase opens a migrated temporary database whose committed writes publish to the returned recorder.
func publishingDatabase(t *testing.T) (context.Context, *gorm.DB, *recordingPublisher) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "publish.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	recorded := &recordingPublisher{}
	if err := rdbms.Observe(db, events.PublishTableChanges(recorded)); err != nil {
		t.Fatal(err)
	}
	return ctx, db, recorded
}

func newAdviceBatch() inbox.NewAdviceBatch {
	return inbox.NewAdviceBatch{
		SourceChatID: -100, SourceThreadKey: "42", InputSnapshot: "snapshot", HomeChatID: 1001, SnapshotMaxMessageID: 10,
		Sources: []inbox.SourceRef{{ChatID: -100, ThreadKey: "42", MessageID: 7}},
	}
}

func discussionMessage(adviceID int64, role, via string) inbox.AdviceDiscussionMessage {
	return inbox.AdviceDiscussionMessage{AdviceID: adviceID, Role: role, Text: "text", Via: via, ChatID: 1001}
}

// Feature: 控制台即時事件
//
//	Scenario: 大腦回覆與控制台送出的討論訊息發 advice-thread（go-live-events-missing-topics: Brain reply in an advice discussion）
//	  Given 一個已存在的建議批次，事件已清空
//	  When 記錄一則大腦回覆（telegram）、再記錄一則控制台送出的訊息
//	  Then 每次發 advice-thread 與 inbox（記錄訊息時同一交易更新建議的 updated_at，批次表有寫入）
func Test_Publish_DiscussionMessage_PublishesAdviceThread(t *testing.T) {
	ctx, db, recorded := publishingDatabase(t)
	advice := repository.NewInboxAdviceRepository(db)
	id, created, err := advice.CreateBatch(ctx, newAdviceBatch(), publishNow)
	if err != nil || !created {
		t.Fatalf("create batch: %v %v", created, err)
	}
	recorded.take()

	brainRecorded, brainErr := advice.RecordDiscussionMessage(ctx, discussionMessage(id, "brain", "telegram"), publishNow)
	brainTopics := recorded.take()
	consoleRecorded, consoleErr := advice.RecordDiscussionMessage(ctx, discussionMessage(id, "user", "console"), publishNow)
	consoleTopics := recorded.take()

	if !brainRecorded || brainErr != nil || !consoleRecorded || consoleErr != nil {
		t.Fatalf("recorded %v %v / %v %v", brainRecorded, brainErr, consoleRecorded, consoleErr)
	}
	want := []event.Topic{event.TopicAdviceThread, event.TopicInbox}
	if !slices.Equal(brainTopics, want) || !slices.Equal(consoleTopics, want) {
		t.Fatalf("brain reply published %v, console message published %v, want %v", brainTopics, consoleTopics, want)
	}
}

// Feature: 控制台即時事件
//
//	Scenario: 新建議批次存入發 inbox（go-live-events-missing-topics: New advice reaches the inbox list）
//	  Given 乾淨的資料庫與已清空的事件
//	  When 存入一個建議批次（含其來源訊息），再讓它走完分析、送出
//	  Then 存入時發 inbox 與 advice-thread；之後每次狀態改變都發 inbox 與 advice-thread
func Test_Publish_AdviceBatchWrites_PublishInbox(t *testing.T) {
	ctx, db, recorded := publishingDatabase(t)
	advice := repository.NewInboxAdviceRepository(db)
	both := []event.Topic{event.TopicAdviceThread, event.TopicInbox}

	id, created, err := advice.CreateBatch(ctx, newAdviceBatch(), publishNow)
	saved := recorded.take()
	reserved, reserveErr := advice.ReserveAnalysis(ctx, id, publishNow, 3, time.Minute)
	reserving := recorded.take()
	ready, readyErr := advice.RecordSuccess(ctx, id, `{"decision":"suggest","summary":"s"}`, publishNow)
	analysed := recorded.take()
	sent, sentErr := advice.RecordDeliverySuccess(ctx, id, 900, nil, publishNow)
	delivered := recorded.take()

	if err != nil || !created || reserveErr != nil || !reserved || readyErr != nil || !ready || sentErr != nil || !sent {
		t.Fatalf("writes failed: %v %v / %v %v / %v %v / %v %v", created, err, reserved, reserveErr, ready, readyErr, sent, sentErr)
	}
	for name, got := range map[string][]event.Topic{"saved": saved, "reserving": reserving, "analysed": analysed, "delivered": delivered} {
		if !slices.Equal(got, both) {
			t.Fatalf("%s published %v, want %v", name, got, both)
		}
	}
}

// Feature: 控制台即時事件
//
//	Scenario: 候選狀態改變發 inbox，沒改到列的寫入不發（go-live-events-missing-topics: New advice reaches the inbox list）
//	  Given 乾淨的資料庫
//	  When 新增一個候選、略過它、再略過一次（已不是 pending）
//	  Then 新增與第一次略過各發 inbox；第二次略過沒有發布
func Test_Publish_CandidateStatusChange_PublishesInbox(t *testing.T) {
	ctx, db, recorded := publishingDatabase(t)
	candidates := repository.NewInboxCandidateRepository(db)

	candidate, err := candidates.Ensure(ctx, inbox.NewCandidate{ChatID: 111, MessageID: 5, Label: "x", Text: "hello"}, publishNow)
	ensured := recorded.take()
	dismissErr := candidates.Dismiss(ctx, candidate.ID, publishNow)
	dismissed := recorded.take()
	againErr := candidates.Dismiss(ctx, candidate.ID, publishNow)
	again := recorded.take()

	if err != nil || dismissErr != nil || againErr == nil {
		t.Fatalf("ensure %v, dismiss %v, second dismiss %v (want an error)", err, dismissErr, againErr)
	}
	want := []event.Topic{event.TopicInbox}
	if !slices.Equal(ensured, want) || !slices.Equal(dismissed, want) || len(again) != 0 {
		t.Fatalf("ensure published %v, dismiss %v, second dismiss %v", ensured, dismissed, again)
	}
}

// Feature: 控制台即時事件
//
//	Scenario: 設定存檔與 agent 模型更新各發 settings（go-live-events-missing-topics: Settings saved）
//	  Given 乾淨的資料庫與一筆 agent 模型
//	  When 存設定、啟停一個模型
//	  Then 每次都發 settings
func Test_Publish_SettingsWrites_PublishSettings(t *testing.T) {
	ctx, db, recorded := publishingDatabase(t)
	if err := db.WithContext(ctx).Exec("INSERT INTO agent_models (profile, model_id, label, source, enabled) VALUES ('agy', 'model-a', 'A', 'cli', 1)").Error; err != nil {
		t.Fatal(err)
	}
	recorded.take()

	saveErr := repository.NewSettingsRepository(db).Save(ctx, settingsdomain.NewFirstRunConfig())
	saved := recorded.take()
	changed, modelErr := repository.NewModelCatalogRepository(db).SetEnabled(ctx, "agy", "model-a", false)
	modelUpdated := recorded.take()

	if saveErr != nil || modelErr != nil || !changed {
		t.Fatalf("save %v, model %v %v", saveErr, changed, modelErr)
	}
	want := []event.Topic{event.TopicSettings}
	if !slices.Equal(saved, want) || !slices.Equal(modelUpdated, want) {
		t.Fatalf("save published %v, model update published %v, want %v", saved, modelUpdated, want)
	}
}
