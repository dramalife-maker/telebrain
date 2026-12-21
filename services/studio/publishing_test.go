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
//	Scenario: 工作室的資料變了才通知控制台：新增、開 session、開任務、寫事件、改狀態、結束 session、刪任務各通知一次 studios；沒改到或失敗的寫入不通知
//	  Given 一個包著真資料表的 repository 與記錄通知的 publisher
//	  When 依序新增工作室、開 PM、開任務、啟動任務、寫事件、改狀態、再改一次已結束的狀態、沒有排隊任務時再啟動、重複新增同名、結束 worker、刪任務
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
	pm, err := repo.OpenSession(h.ctx, studiodomain.NewSession{StudioID: created.ID, Role: studiodomain.RolePM, TaskText: "工作室 PM"}, now)
	if err != nil {
		t.Fatal(err)
	}
	task, err := repo.CreateTask(h.ctx, studiodomain.NewTask{StudioID: created.ID, Title: "TODO", TaskText: "整理 TODO"}, pm.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	started, found, err := repo.StartNext(h.ctx, created.ID, studiodomain.DefaultLimits, now)
	if err != nil || !found {
		t.Fatal(found, err)
	}
	if _, err := repo.AppendEvent(h.ctx, studiodomain.Event{StudioID: created.ID, SessionID: started.Worker.ID, TaskID: &task.ID, Kind: studiodomain.EventProgress, Summary: "在跑", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	afterWrites := recorder.count()
	if _, err := repo.SetStatus(h.ctx, pm.ID, studiodomain.SessionDone, now); err != nil {
		t.Fatal(err)
	}
	afterStatus := recorder.count()
	again, _ := repo.SetStatus(h.ctx, pm.ID, studiodomain.SessionFailed, now)
	_, more, _ := repo.StartNext(h.ctx, created.ID, studiodomain.DefaultLimits, now)
	_, duplicate := repo.CreateStudio(h.ctx, studiodomain.Draft{Name: "整理"}, now)
	afterNothing := recorder.count()
	if _, err := repo.EndSession(h.ctx, started.Worker.ID, studiodomain.SessionStopped, nil, now); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteTask(h.ctx, task.ID); err != nil {
		t.Fatal(err)
	}

	if afterWrites != 5 || afterStatus != 6 || again || more || !errors.Is(duplicate, studiodomain.ErrNameTaken) || afterNothing != 6 || recorder.count() != 8 {
		t.Fatalf("after writes %d, status %d, nothing %d, now %d; again %v, more %v, duplicate %v", afterWrites, afterStatus, afterNothing, recorder.count(), again, more, duplicate)
	}
	for _, topic := range recorder.topics {
		if topic != event.TopicStudios {
			t.Errorf("topic %q", topic)
		}
	}
}

// Feature: 完成未看
//
//	Scenario: 標已讀有改到才通知控制台，再標一次或標沒有回報的任務不通知
//	  Given 一個包著真資料表的 repository 與記錄通知的 publisher，一件交了回報的任務
//	  When 標已讀、再標一次、標一件沒有回報的任務
//	  Then 只有第一次通知 studios
//
// spectra-scenario: studios / Marking twice changes nothing
func Test_PublishingRepository_MarkReadAnnouncesOnlyAChange(t *testing.T) {
	h := newHarness(t, func(options *harnessOptions) { options.unstarted = true })
	recorder := &topicRecorder{}
	repo := studioservice.NewPublishingRepository(h.repo, recorder)
	now := h.clock.Now()
	created, err := repo.CreateStudio(h.ctx, studiodomain.Draft{Name: "整理"}, now)
	if err != nil {
		t.Fatal(err)
	}
	pm, err := repo.OpenSession(h.ctx, studiodomain.NewSession{StudioID: created.ID, Role: studiodomain.RolePM, TaskText: "工作室 PM"}, now)
	if err != nil {
		t.Fatal(err)
	}
	var tasks []studiodomain.Task
	for _, text := range []string{"整理 TODO", "盤點"} {
		task, err := repo.CreateTask(h.ctx, studiodomain.NewTask{StudioID: created.ID, TaskText: text}, pm.ID, now)
		if err != nil {
			t.Fatal(err)
		}
		tasks = append(tasks, task)
		if _, found, err := repo.StartNext(h.ctx, created.ID, studiodomain.DefaultLimits, now); err != nil || !found {
			t.Fatal(found, err)
		}
	}
	report := `{"conclusion":"好了"}`
	if _, err := repo.ReportTask(h.ctx, tasks[0].ID, studiodomain.Event{StudioID: created.ID, SessionID: pm.ID, Kind: studiodomain.EventReport, Summary: "好了", ReportJSON: &report, CreatedAt: now}, now); err != nil {
		t.Fatal(err)
	}
	before := recorder.count()

	first, _ := repo.MarkRead(h.ctx, tasks[0].ID, now)
	afterFirst := recorder.count()
	second, _ := repo.MarkRead(h.ctx, tasks[0].ID, now)
	noReport, _ := repo.MarkRead(h.ctx, tasks[1].ID, now)

	if !first || second || noReport || afterFirst != before+1 || recorder.count() != afterFirst {
		t.Fatalf("marked %v %v %v; announcements before %d, after the first %d, in the end %d", first, second, noReport, before, afterFirst, recorder.count())
	}
}

// Feature: 全部標為已讀
//
//	Scenario: 全部標為已讀有改到才通知控制台一次，沒有未讀時不通知
//	  Given 一個包著真資料表的 repository 與記錄通知的 publisher，一個工作室有兩件交了回報的任務
//	  When 標整個工作室、再標一次
//	  Then 第一次通知一次 studios，第二次不通知
//
// spectra-scenario: studios / All tasks of one studio are marked read
func Test_PublishingRepository_MarkStudioReadAnnouncesOnce(t *testing.T) {
	h := newHarness(t, func(options *harnessOptions) { options.unstarted = true })
	recorder := &topicRecorder{}
	repo := studioservice.NewPublishingRepository(h.repo, recorder)
	now := h.clock.Now()
	created, err := repo.CreateStudio(h.ctx, studiodomain.Draft{Name: "整理"}, now)
	if err != nil {
		t.Fatal(err)
	}
	pm, err := repo.OpenSession(h.ctx, studiodomain.NewSession{StudioID: created.ID, Role: studiodomain.RolePM, TaskText: "工作室 PM"}, now)
	if err != nil {
		t.Fatal(err)
	}
	report := `{"conclusion":"好了"}`
	for _, text := range []string{"整理 TODO", "盤點"} {
		task, err := repo.CreateTask(h.ctx, studiodomain.NewTask{StudioID: created.ID, TaskText: text}, pm.ID, now)
		if err != nil {
			t.Fatal(err)
		}
		if _, found, err := repo.StartNext(h.ctx, created.ID, studiodomain.DefaultLimits, now); err != nil || !found {
			t.Fatal(found, err)
		}
		if _, err := repo.ReportTask(h.ctx, task.ID, studiodomain.Event{StudioID: created.ID, SessionID: pm.ID, Kind: studiodomain.EventReport, Summary: "好了", ReportJSON: &report, CreatedAt: now}, now); err != nil {
			t.Fatal(err)
		}
	}
	before := recorder.count()

	first, _ := repo.MarkStudioRead(h.ctx, created.ID, now)
	afterFirst := recorder.count()
	second, _ := repo.MarkStudioRead(h.ctx, created.ID, now)

	if !first || second || afterFirst != before+1 || recorder.count() != afterFirst {
		t.Fatalf("marked %v %v; announcements before %d, after the first %d, in the end %d", first, second, before, afterFirst, recorder.count())
	}
}
