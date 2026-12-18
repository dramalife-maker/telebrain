package studio_test

import (
	"errors"
	"sync"
	"testing"

	"telebrain/domain/event"
	studiodomain "telebrain/domain/studio"
	studioservice "telebrain/services/studio"
)

type topicRecorder struct {
	mutex  sync.Mutex
	topics []event.Topic
}

func (recorder *topicRecorder) Publish(topic event.Topic) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recorder.topics = append(recorder.topics, topic)
}

func (recorder *topicRecorder) count() int {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	return len(recorder.topics)
}

// Feature: 工作室
//
//	Scenario: 工作室的資料變了才通知控制台：新增、開 session、改狀態、寫事件、標已讀各通知一次 studios；失敗或沒改到的寫入不通知
//	  Given 一個包著真資料表的 repository 與記錄通知的 publisher
//	  When 依序新增工作室、開窗口、寫事件、改狀態、再改一次已結束的狀態、標已讀兩次、重複新增同名
//	  Then 每個有改到的寫入通知一次 studios；沒改到與失敗的不通知
//
// spectra-scenario: studios / Status follows events
func Test_PublishingRepository_AnnouncesOnlyWhatChanged(t *testing.T) {
	h := newHarness(t, func(options *harnessOptions) { options.unstarted = true })
	recorder := &topicRecorder{}
	repo := studioservice.NewPublishingRepository(h.repo, recorder)
	now := h.clock.Now()
	created, err := repo.CreateStudio(h.ctx, studiodomain.Draft{Name: "整理"}, now)
	if err != nil {
		t.Fatal(err)
	}
	window, err := repo.OpenSession(h.ctx, studiodomain.NewSession{StudioID: created.ID, Role: studiodomain.RoleWindow, TaskText: "整理"}, studiodomain.DefaultLimits, now)
	if err != nil {
		t.Fatal(err)
	}
	report := `{"conclusion":"好","summary":"好了"}`
	stored, err := repo.AppendEvent(h.ctx, studiodomain.Event{StudioID: created.ID, SessionID: window.ID, Kind: studiodomain.EventReport, Summary: "好", ReportJSON: &report, Notify: true, CreatedAt: now})
	if err != nil {
		t.Fatal(err)
	}
	afterWrites := recorder.count()
	if _, err := repo.SetStatus(h.ctx, window.ID, studiodomain.SessionDone, now); err != nil {
		t.Fatal(err)
	}
	afterStatus := recorder.count()
	again, _ := repo.SetStatus(h.ctx, window.ID, studiodomain.SessionFailed, now)
	if _, err := repo.MarkRead(h.ctx, stored.ID, now); err != nil {
		t.Fatal(err)
	}
	afterRead := recorder.count()
	secondRead, _ := repo.MarkRead(h.ctx, stored.ID, now)
	_, duplicate := repo.CreateStudio(h.ctx, studiodomain.Draft{Name: "整理"}, now)

	if afterWrites != 3 || afterStatus != 4 || again || afterRead != 5 || secondRead || !errors.Is(duplicate, studiodomain.ErrNameTaken) || recorder.count() != 5 {
		t.Fatalf("after writes %d, status %d, read %d, now %d; again %v, second read %v, duplicate %v", afterWrites, afterStatus, afterRead, recorder.count(), again, secondRead, duplicate)
	}
	for _, topic := range recorder.topics {
		if topic != event.TopicStudios {
			t.Errorf("topic %q", topic)
		}
	}
}

// Feature: 工作室
//
//	Scenario: 新增工作室時窗口模型或強度不合格就拒絕，什麼都不存
//	  Given 模型規則只收 sonnet 與 opus
//	  When 新增窗口模型是 gpt-x 的工作室，再新增強度含空白的
//	  Then 兩次都回 ModelRefused 並點名那個值；資料表沒有工作室；合格的新增成功
//
// spectra-scenario: studios / Creating a studio makes its folder
func Test_Manager_CreateStudio_RefusesAWindowModelTheRulesRefuse(t *testing.T) {
	h := newHarness(t)

	_, modelErr := h.manager.CreateStudio(h.ctx, studiodomain.Draft{Name: "甲", ProviderID: claudeProviderID, WindowModel: "gpt-x"})
	_, effortErr := h.manager.CreateStudio(h.ctx, studiodomain.Draft{Name: "乙", ProviderID: claudeProviderID, WindowEffort: "high; rm"})
	stored, _ := h.repo.Studios(h.ctx)
	_, okErr := h.manager.CreateStudio(h.ctx, studiodomain.Draft{Name: "丙", ProviderID: claudeProviderID, WindowModel: "sonnet", WindowEffort: "high"})

	var refused *studiodomain.ModelRefused
	if !errors.As(modelErr, &refused) || refused.Error() == "" || !errors.As(effortErr, &refused) || len(stored) != 0 || okErr != nil {
		t.Fatalf("model %v, effort %v, stored %d, ok %v", modelErr, effortErr, len(stored), okErr)
	}
}
