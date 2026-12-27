package repository

import (
	"errors"
	"sync"
	"testing"
	"time"

	"telebrain/domain/studio"
)

// Feature: 在等的工作室決定
//
//	Scenario: 不管任務是誰派的都列出來，先問的在前；讀得到一項的內容
//	  Given 兩個工作室各一件任務，第二個先問、第一個後問
//	  When 列出決定，再讀其中一項
//	  Then 先問的在前，帶工作室名稱、任務、問題與選項；編號是 asked 事件的編號
//
// spectra-scenario: studio-decisions / Decision of a studio's own task is listed
func Test_StudioRepository_Decisions(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	_, later := repository.mustRunningTask(ctx, t, "一", "整理 TODO")
	_, first := repository.mustRunningTask(ctx, t, "官網改版", "換首頁大圖")
	options := []studio.Option{{Label: "店面外觀", Desc: "橫的"}, {Label: "產品近照"}}
	if _, err := repository.Ask(ctx, first.Task.ID, first.Worker.ID, "首頁大圖要用哪一張？", options, studioNow); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.Ask(ctx, later.Task.ID, later.Worker.ID, "要合併嗎", options, studioNow.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}

	waiting, err := repository.Decisions(ctx)
	if err != nil || len(waiting) != 2 {
		t.Fatalf("waiting %+v, %v", waiting, err)
	}
	one, err := repository.Decision(ctx, waiting[0].ID)

	if waiting[0].Task.ID != first.Task.ID || waiting[0].StudioName != "官網改版" || !waiting[0].AskedAt.Equal(studioNow) || waiting[1].Task.ID != later.Task.ID {
		t.Errorf("waiting %+v", waiting)
	}
	if err != nil || one.ID != waiting[0].ID || one.Task.Question != "首頁大圖要用哪一張？" || len(one.Task.Options) != 2 || one.Task.Options[0].Desc != "橫的" || one.Task.TaskText != "換首頁大圖" {
		t.Errorf("read %+v, %v", one, err)
	}
	events, _ := repository.TaskEvents(ctx, first.Task.ID)
	if last := events[len(events)-1]; last.Kind != studio.EventAsked || last.ID != one.ID {
		t.Errorf("the decision is %d, the question event %+v", one.ID, last)
	}
}

// Feature: 用編號回答一項決定
//
//	Scenario: 答過、換成新問題、任務結束的編號都答不到，也不影響現在在等的那一題；不是問題的編號找不到；重啟後接續編號不變
//	  Given 任務問了第一題
//	  When 回答第一題、問第二題、再用第一題的編號讀與回答、重啟打斷後讀第二題、接續後再答第二題
//	  Then 用舊編號的都是 ErrDecisionHandled，第二題照樣在等；打斷時第二題是 ErrDecisionHandled，接續後同一個編號答得成；其他事件的編號是 ErrNotFound
//
// spectra-scenario: studio-decisions / Stale page answers an old question
// spectra-scenario: studio-decisions / Restart interrupts the waiting task
func Test_StudioRepository_Answer_ByDecision(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	_, started := repository.mustRunningTask(ctx, t, "一", "整理 TODO")
	options := []studio.Option{{Label: "要"}, {Label: "不要"}}
	choice := 0
	ask := func(question string) studio.Decision {
		t.Helper()
		if _, err := repository.Ask(ctx, started.Task.ID, started.Worker.ID, question, options, studioNow); err != nil {
			t.Fatal(err)
		}
		waiting, err := repository.Decisions(ctx)
		if err != nil || len(waiting) != 1 {
			t.Fatalf("waiting %+v, %v", waiting, err)
		}
		return waiting[0]
	}
	answer := func(decision studio.Decision) error {
		_, err := repository.Answer(ctx, studio.AnswerDraft{TaskID: started.Task.ID, DecisionID: decision.ID, Choice: &choice, Summary: "要"}, studioNow)
		return err
	}

	first := ask("第一題")
	if err := answer(first); err != nil {
		t.Fatal(err)
	}
	afterAnswer := answer(first)
	second := ask("第二題")
	_, staleRead := repository.Decision(ctx, first.ID)
	staleAnswer := answer(first)
	if still, err := repository.Decision(ctx, second.ID); err != nil || still.Task.Question != "第二題" {
		t.Errorf("the second question is %+v, %v", still, err)
	}
	for name, err := range map[string]error{"answered twice": afterAnswer, "stale read": staleRead, "stale answer": staleAnswer} {
		if !errors.Is(err, studio.ErrDecisionHandled) {
			t.Errorf("%s: %v", name, err)
		}
	}
	events, _ := repository.TaskEvents(ctx, started.Task.ID)
	for _, id := range []int64{events[0].ID, 99999} {
		if _, err := repository.Decision(ctx, id); !errors.Is(err, studio.ErrNotFound) {
			t.Errorf("event %d: %v", id, err)
		}
	}

	if _, err := repository.InterruptRunning(ctx, studioNow); err != nil {
		t.Fatal(err)
	}
	interrupted := answer(second)
	none, err := repository.Decisions(ctx)
	if !errors.Is(interrupted, studio.ErrDecisionHandled) || err != nil || len(none) != 0 {
		t.Errorf("interrupted: %v; waiting %+v, %v", interrupted, none, err)
	}
	if _, err := repository.ResumeTask(ctx, started.Task.ID, studioNow); err != nil {
		t.Fatal(err)
	}
	if again, err := repository.Decision(ctx, second.ID); err != nil || again.Task.Question != "第二題" {
		t.Errorf("after the resume %+v, %v", again, err)
	}
	if err := answer(second); err != nil {
		t.Errorf("answer after the resume: %v", err)
	}
}

// Feature: 兩個答案同時送
//
//	Scenario: 手機和控制台同時回答同一題，只有一個成功
//	  Given 任務在等一題
//	  When 兩個答案同時送
//	  Then 一個成功，一個 ErrDecisionHandled；只有一筆 answered 事件
//
// spectra-scenario: studio-decisions / Stale page answers an old question
func Test_StudioRepository_Answer_TwoAtOnce(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	_, started := repository.mustRunningTask(ctx, t, "一", "整理 TODO")
	if _, err := repository.Ask(ctx, started.Task.ID, started.Worker.ID, "要合併嗎", []studio.Option{{Label: "要"}, {Label: "不要"}}, studioNow); err != nil {
		t.Fatal(err)
	}
	waiting, err := repository.Decisions(ctx)
	if err != nil || len(waiting) != 1 {
		t.Fatal(waiting, err)
	}

	failures := make([]error, 2)
	var group sync.WaitGroup
	for index := range failures {
		group.Go(func() {
			_, failures[index] = repository.Answer(ctx, studio.AnswerDraft{TaskID: started.Task.ID, DecisionID: waiting[0].ID, Choice: &index, Summary: "選了"}, studioNow)
		})
	}
	group.Wait()

	answered := 0
	for _, failure := range failures {
		if failure == nil {
			answered++
		} else if !errors.Is(failure, studio.ErrDecisionHandled) {
			t.Errorf("the other answer failed with %v", failure)
		}
	}
	events, _ := repository.TaskEvents(ctx, started.Task.ID)
	kept := 0
	for _, event := range events {
		if event.Kind == studio.EventAnswered {
			kept++
		}
	}
	if answered != 1 || kept != 1 {
		t.Errorf("%d answers succeeded, %d answered events", answered, kept)
	}
}

// Feature: 清理舊紀錄
//
//	Scenario: 還在等的問題放再久也不會被清掉
//	  Given 任務在等一題，問題比保留期限還舊
//	  When 清理
//	  Then 那一項決定還列得出來，也還答得了
//
// spectra-scenario: studio-decisions / Decision of a studio's own task is listed
func Test_StudioRepository_Prune_KeepsAWaitingQuestion(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	_, started := repository.mustRunningTask(ctx, t, "一", "整理 TODO")
	if _, err := repository.Ask(ctx, started.Task.ID, started.Worker.ID, "要合併嗎", []studio.Option{{Label: "要"}, {Label: "不要"}}, studioNow); err != nil {
		t.Fatal(err)
	}

	pruned, err := repository.Prune(ctx, studioNow.AddDate(1, 0, 0), studioNow.AddDate(1, 0, 0))
	waiting, waitingErr := repository.Decisions(ctx)

	if err != nil || pruned.Events == 0 || waitingErr != nil || len(waiting) != 1 {
		t.Fatalf("pruned %+v %v, waiting %+v %v", pruned, err, waiting, waitingErr)
	}
	if _, err := repository.Answer(ctx, studio.AnswerDraft{TaskID: started.Task.ID, DecisionID: waiting[0].ID, Summary: "合併"}, studioNow); err != nil {
		t.Errorf("answer: %v", err)
	}
}

// Feature: 記住那一則通知
//
//	Scenario: 沒有通知時讀到沒有；存兩次只留後一則；清掉就沒有了
//	  Given 空的資料庫
//	  When 讀、存一則、存另一則、讀、清掉、再讀
//	  Then 依序是沒有、後一則（含按鈕與時間）、沒有
//
// spectra-scenario: studio-decisions / Last decision is answered
func Test_DecisionNoticeRepository(t *testing.T) {
	ctx, studios := newStudioRepository(t)
	repository := NewDecisionNoticeRepository(studios.db)
	_, before, beforeErr := repository.Notice(ctx)
	former := studio.DecisionNotice{ChatID: 1001, MessageID: 70, Shown: studio.NoticeView{Text: "一"}, SentAt: studioNow}
	latest := studio.DecisionNotice{ChatID: 1002, MessageID: 71, Shown: studio.NoticeView{Text: "二", Button: &studio.NoticeButton{Label: "去", URL: "https://tb.example.com?open=studio&x"}}, SentAt: studioNow.Add(time.Hour)}
	for _, notice := range []studio.DecisionNotice{former, latest} {
		if err := repository.SaveNotice(ctx, notice); err != nil {
			t.Fatal(err)
		}
	}
	stored, found, err := repository.Notice(ctx)
	clearErr := repository.ClearNotice(ctx)
	_, after, afterErr := repository.Notice(ctx)

	if before || beforeErr != nil || after || afterErr != nil || clearErr != nil {
		t.Errorf("before %v %v, after %v %v, clear %v", before, beforeErr, after, afterErr, clearErr)
	}
	if err != nil || !found || stored.ChatID != latest.ChatID || stored.MessageID != latest.MessageID || !stored.Shown.Equal(latest.Shown) || !stored.SentAt.Equal(latest.SentAt) {
		t.Errorf("stored %+v %v, %v", stored, found, err)
	}
}
