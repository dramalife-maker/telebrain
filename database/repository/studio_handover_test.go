package repository

import (
	"errors"
	"strings"
	"testing"
	"time"

	"telebrain/domain/homemessage"
	"telebrain/domain/studio"
)

// Feature: 主場訊息
//
//	Scenario: 擁有者在主場的訊息存一次，同一則平台訊息再存回同一個編號；依編號照順序讀，沒有的編號略過；7 天前的訊息被清掉
//	  Given 空的資料庫
//	  When 存 501、再存一次 501、存 8 天前帶附件的 502，讀 [2, 9, 1]，清掉 7 天前的
//	  Then 501 兩次是同一個編號；讀到 502、501；附件只記名稱；清理刪掉送出時間在界線之前的
//
// spectra-scenario: home-message-ids / Owner's message gets an id
// spectra-scenario: home-message-ids / Old owner message is removed
func Test_HomeMessageRepository_RecordReadAndPrune(t *testing.T) {
	ctx, db, _ := adviceDatabase(t)
	repository := NewHomeMessageRepository(db)
	thread := "5"
	first, err := repository.Record(ctx, homemessage.Message{ChatID: "-100", ThreadID: &thread, PlatformMessageID: "501", Body: "  交給整理工作室 ", SentAt: studioNow, CreatedAt: studioNow})
	again, againErr := repository.Record(ctx, homemessage.Message{ChatID: "-100", ThreadID: &thread, PlatformMessageID: "501", Body: "別的", SentAt: studioNow, CreatedAt: studioNow})
	photo, photoErr := repository.Record(ctx, homemessage.Message{ChatID: "-100", PlatformMessageID: "502", Attachments: []homemessage.Attachment{{Name: "a.png", Photo: true}},
		SentAt: studioNow.AddDate(0, 0, -8), CreatedAt: studioNow})
	_, emptyErr := repository.Record(ctx, homemessage.Message{ChatID: "-100", PlatformMessageID: "503", SentAt: studioNow, CreatedAt: studioNow})

	if err != nil || againErr != nil || photoErr != nil || emptyErr == nil || again.ID != first.ID || first.Body != "交給整理工作室" || *first.ThreadID != "5" {
		t.Fatalf("first %+v %v, again %+v %v, photo %v, empty %v", first, err, again, againErr, photoErr, emptyErr)
	}
	read, err := repository.Messages(ctx, []int64{photo.ID, 9, first.ID})
	if err != nil || len(read) != 2 || read[0].ID != photo.ID || read[1].ID != first.ID || read[0].Text() != "（附件：圖片 a.png，工作室看不到）" {
		t.Fatalf("read %+v %v", read, err)
	}
	pruned, err := repository.Prune(ctx, studioNow.AddDate(0, 0, -homemessage.RetentionDays))
	left, _ := repository.Messages(ctx, []int64{first.ID, photo.ID})
	if err != nil || pruned != 1 || len(left) != 1 || left[0].ID != first.ID {
		t.Errorf("pruned %d %v, left %+v", pruned, err, left)
	}
}

// Feature: 協調者轉交
//
//	Scenario: 一次轉交在一個寫入裡抄原話、存協調者訊息、排進 PM 佇列；同一則原話再轉交沿用同一則複本；轉交而開的任務記下來源，它的問題要通知協調者；列表排序與上限
//	  Given 工作室與它的 PM
//	  When 轉交兩次（第二次同一則原話），用第二次轉交開任務並問問題，再開一件工作室自己的任務
//	  Then 只有一則複本；協調者訊息帶複本編號；佇列項目是轉交；任務來源是協調者；問題事件要通知且帶問題；列表需要你在前；任務數正確；空的轉交與四則原話被拒
//
// spectra-scenario: studios / Coordinator passes on the owner's words
// spectra-scenario: studios / Question on a handed-over task reaches the coordinator
func Test_StudioRepository_Handover(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	row := repository.mustStudio(ctx, t, "整理")
	pmRow := repository.mustOpen(ctx, t, pm(row.ID))
	words := studio.HomeWords{HomeMessageID: 12, Text: "交給整理工作室", SaidAt: studioNow.Add(-time.Minute)}

	first, err := repository.Handover(ctx, studio.HandoverDraft{StudioID: row.ID, Owner: []studio.HomeWords{words}}, studioNow)
	if err != nil {
		t.Fatal(err)
	}
	second, err := repository.Handover(ctx, studio.HandoverDraft{StudioID: row.ID, Text: "再補一句", Owner: []studio.HomeWords{words}}, studioNow)
	if err != nil {
		t.Fatal(err)
	}
	if first.Copies[0].ID != second.Copies[0].ID || !first.Copies[0].SaidAt.Equal(words.SaidAt) || first.Message.Body != studio.EmptyHandover ||
		len(second.Message.Quoted) != 1 || second.Message.Quoted[0] != first.Copies[0].ID || !second.Item.Handover || second.Item.SourceMessageID != second.Message.ID ||
		!strings.HasPrefix(second.Item.Body, "[協調者轉交 #") {
		t.Fatalf("first %+v, second %+v", first, second)
	}
	queued, err := repository.PMQueue(ctx)
	if err != nil || len(queued) != 2 || !queued[1].Handover || queued[1].SourceMessageID != second.Message.ID {
		t.Fatalf("queue %+v %v", queued, err)
	}
	if _, err := repository.Handover(ctx, studio.HandoverDraft{StudioID: row.ID}, studioNow); !errors.Is(err, studio.ErrHandoverOwner) {
		t.Errorf("handover without owner words: %v", err)
	}
	if _, err := repository.Handover(ctx, studio.HandoverDraft{StudioID: row.ID, Owner: []studio.HomeWords{words, words, words, words}}, studioNow); !errors.Is(err, studio.ErrHandoverOwner) {
		t.Errorf("handover of four: %v", err)
	}

	handed, err := repository.CreateTask(ctx, studio.NewTask{StudioID: row.ID, TaskText: "整理 TODO", SourceMessageID: second.Message.ID}, pmRow.ID, studioNow)
	if err != nil || !handed.FromCoordinator() {
		t.Fatalf("task %+v %v", handed, err)
	}
	own := repository.mustTask(ctx, t, row.ID, pmRow.ID, "工作室自己的")
	started := repository.mustStart(ctx, t, row.ID)
	repository.mustStart(ctx, t, row.ID)
	asked, err := repository.Ask(ctx, handed.ID, started.Worker.ID, "要合併嗎", []studio.Option{{Label: "要"}, {Label: "不要"}}, studioNow)
	if err != nil {
		t.Fatal(err)
	}
	events, _ := repository.TaskEvents(ctx, handed.ID)
	last := events[len(events)-1]
	if asked.Status != studio.TaskNeedsYou || last.Kind != studio.EventAsked || !last.Notify || last.DetailJSON == nil || !strings.Contains(*last.DetailJSON, "要合併嗎") {
		t.Errorf("asked %+v, event %+v", asked, last)
	}
	if told, err := repository.QuestionDelivered(ctx, handed.ID, *asked.AskedAt); err != nil || told != nil {
		t.Errorf("question told before delivery: %v %v", told, err)
	}
	given := studioNow.Add(2 * time.Minute)
	if _, err := repository.MarkDelivered(ctx, last.ID, given); err != nil {
		t.Fatal(err)
	}
	if told, err := repository.QuestionDelivered(ctx, handed.ID, *asked.AskedAt); err != nil || told == nil || !told.Equal(given) {
		t.Errorf("question told %v %v, want %v", told, err, given)
	}

	long, _ := homemessage.Message{ChatID: "-100", PlatformMessageID: "900", Body: strings.Repeat("字", homemessage.MaxBodyChars),
		Attachments: []homemessage.Attachment{{Name: "a.png", Photo: true}}}.Clean()
	if _, err := repository.Handover(ctx, studio.HandoverDraft{StudioID: row.ID, Owner: []studio.HomeWords{{HomeMessageID: 13, Text: long.Text(), SaidAt: studioNow}}}, studioNow); err != nil {
		t.Errorf("a long message with an attachment was not copied: %v", err)
	}

	listed, err := repository.CoordinatorTasks(ctx, 0, studioNow.AddDate(0, 0, -3), 30)
	if err != nil || len(listed) != 2 || listed[0].ID != handed.ID || listed[1].ID != own.ID {
		t.Errorf("listed %+v %v", listed, err)
	}
	counts, err := repository.TaskCounts(ctx)
	if err != nil || counts[row.ID][studio.TaskNeedsYou] != 1 || counts[row.ID][studio.TaskRunning] != 1 {
		t.Errorf("counts %+v %v", counts, err)
	}
}
