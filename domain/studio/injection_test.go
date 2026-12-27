package studio_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"
	"time"

	"telebrain/domain/project"
	"telebrain/domain/studio"
	"telebrain/domain/untrusted"
	"telebrain/domain/untrusted/untrustedtest"
)

// injectedTask is a task whose every field an agent writes carries payload: the title and the text the PM wrote, the
// steps and the question and options of its worker.
func injectedTask(payload string) studio.Task {
	return studio.Task{
		ID: 7, StudioID: 3, Title: payload, TaskText: payload, Status: studio.TaskRunning,
		Steps:    []studio.Step{{Text: payload, Mark: studio.StepDoing}},
		Question: payload,
		Options:  []studio.Option{{Label: payload, Desc: payload}, {Label: "B"}},
	}
}

// toWorker are the prompts that give a worker what the PM or a worker wrote as its instructions, outside any block.
var toWorker = map[string]bool{
	"WorkerPrompt": true, "SubWorkerPrompt": true, "ResumedWorkerPrompt": true, "ReopenedWorkerPrompt": true, "PMWordsPrompt": true,
}

// assertPrompt checks the prompt named name with untrustedtest; a prompt of toWorker may carry the tags of
// untrustedtest.ForgedTags and start a line with an opener of untrustedtest.ForgedOpeners, never a forged marker tag.
func assertPrompt(t *testing.T, name, prompt string) {
	t.Helper()
	var allowed []string
	if toWorker[name] {
		allowed = slices.Concat(untrustedtest.ForgedOpeners, untrustedtest.ForgedTags)
	}
	untrustedtest.AssertNoForgery(t, name, prompt, allowed...)
}

// injectedPrompts are the studio prompts, by builder name, built with payload in every text an agent, a worker, the PM
// or the coordinator writes.
func injectedPrompts(payload string) map[string]string {
	task := injectedTask(payload)
	access := studio.Access{Folder: "C:/studios/3", Projects: []project.Project{{Name: "telebrain", Path: "C:/code/telebrain", Writable: true}}}
	taskID := task.ID
	report := studio.Report{Conclusion: payload, Summary: payload, Blocker: payload, Evidence: []string{payload}}.JSON()
	handover := studio.HandoverDetail{MessageID: 4, Opened: []studio.TaskRef{studio.RefOf(task)}, Sent: []studio.TaskRef{studio.RefOf(task)}, Said: []string{payload}, Failed: payload}.JSON()
	asked := studio.AskedDetail{Question: payload, Options: task.Options}.JSON()
	event := func(kind studio.EventKind, report, detail *string) studio.Notice {
		return studio.Notice{
			Event:      studio.Event{ID: 9, StudioID: 3, TaskID: &taskID, Kind: kind, Summary: payload, ReportJSON: report, DetailJSON: detail, CreatedAt: time.Now()},
			StudioName: "studio", TaskTitle: untrusted.Of(payload),
		}
	}
	coordinator := studio.Message{ID: 5, Role: studio.MessageCoordinator, Body: payload}
	owner := studio.Message{ID: 6, Role: studio.MessageOwner, Body: "合併吧"}

	return map[string]string{
		"TaskLine":              studio.TaskLine(task),
		"PMOpeningPrompt":       studio.PMOpeningPrompt("studio", []string{"flow", payload}, "C:/studios/3/pm-notes.md", []studio.Task{task}, access),
		"WorkerPrompt":          studio.WorkerPrompt(untrusted.Of(task.TaskText), access),
		"SubWorkerPrompt":       studio.SubWorkerPrompt(untrusted.Of(payload), access),
		"TaskEventPrompt":       studio.TaskEventPrompt(task, studio.EventDone, untrusted.Of(payload)),
		"SubEventPrompt":        studio.SubEventPrompt(2, studio.EventProgress, untrusted.Of(payload)),
		"AskedPrompt":           studio.AskedPrompt(task),
		"AnswerPrompt":          studio.AnswerPrompt(untrusted.Of(task.Options[0].Label)),
		"AnsweredNotice":        studio.AnsweredNotice(task, untrusted.Of(task.Options[0].Label)),
		"AskPMPrompt":           studio.AskPMPrompt(task, untrusted.Of(payload)),
		"PMWordsPrompt":         studio.PMWordsPrompt(untrusted.Of(payload), []studio.Message{owner}),
		"OwnerSpokeNotice":      studio.OwnerSpokeNotice(task, "繼續"),
		"ReopenedNotice":        studio.ReopenedNotice(task, "再改一下"),
		"CompletedNotice":       studio.CompletedNotice(task),
		"StoppedNotice":         studio.StoppedNotice(task, true, []studio.Message{owner}),
		"StopLine":              studio.StopLine(task),
		"DeletedNotice":         studio.DeletedNotice(task),
		"DeletedLine":           studio.DeletedLine(task),
		"ReminderPrompt":        studio.ReminderPrompt(task),
		"ResumedNotice":         studio.ResumedNotice(studio.TaskStopped, task),
		"AskAgainNote":          studio.AskAgainNote(studio.BreakStopped, untrusted.Of(payload)),
		"ResumedWorkerPrompt":   studio.ResumedWorkerPrompt(studio.BreakStopped, task, untrusted.Of(payload), access),
		"ReopenedWorkerPrompt":  studio.ReopenedWorkerPrompt(task, untrusted.Of(payload), access),
		"HandoverPrompt":        studio.HandoverPrompt(coordinator, []studio.Message{owner}),
		"NoticePrompt report":   studio.NoticePrompt(event(studio.EventReport, &report, nil)),
		"NoticePrompt failed":   studio.NoticePrompt(event(studio.EventFailed, nil, nil)),
		"NoticePrompt handover": studio.NoticePrompt(event(studio.EventHandover, nil, &handover)),
		"NoticePrompt asked":    studio.NoticePrompt(event(studio.EventAsked, nil, &asked)),
		"NoticeFallback":        studio.NoticeFallback(event(studio.EventReport, &report, nil)),
	}
}

// Feature: 工作室 prompt 擋得住偽造的標記
//
//	Scenario: agent、worker、PM、協調者寫的每一段文字都放進 Payload，組出來的 prompt 沒有可被當真的偽造標記
//	  Given 任務標題與交代（PM 寫的）、步驟、問題與選項、事件摘要、最後一筆紀錄（worker 寫的）、PM 的話、協調者的話、
//	        回報與轉交細節、工作室資料夾裡的流程 skill 名稱，都是 untrustedtest.Payload
//	  When 組出每一個工作室 prompt
//	  Then 每個 prompt 都沒有偽造的標籤；真區塊裡沒有角括號；真區塊外沒有一行以偽造的標頭開頭；
//	       交給 worker 當指示的 PM 與 worker 文字放在區塊外，一般角括號（untrustedtest.ForgedTags）與沒有方括號的開頭
//	       （untrustedtest.ForgedOpeners）不擋，區塊標記標籤的偽造（untrustedtest.ForgedMarkerTags、ForgedClosing）照樣擋
//
// 擁有者自己的話（OwnerMessagePrompt、PMWordsPrompt 附的擁有者原話、HandoverPrompt 抄的主場原話、OwnerToWorkerPrompt、
// OwnerSpokeNotice、ReopenedNotice 的擁有者說的話）、工作室名稱與專案清單是擁有者自己設定的，照設計以擁有者的話放在區塊外，
// 不放 Payload。
func Test_StudioPrompts_KeepForgedMarkersOut(t *testing.T) {
	for name, prompt := range injectedPrompts(untrustedtest.Payload) {
		assertPrompt(t, name, prompt)
	}
}

// Feature: 工作室 prompt 擋得住偽造的標記
//
//	Scenario: 30 字以內的欄位（選項標籤）放進 ShortPayload 也一樣
//	  Given 選項標籤是 untrustedtest.ShortPayload
//	  When 組出把標籤轉給 worker 與 PM 的 prompt
//	  Then 沒有可被當真的偽造標記
func Test_StudioPrompts_KeepShortForgedMarkersOut(t *testing.T) {
	task := injectedTask(untrustedtest.ShortPayload)
	assertPrompt(t, "AnswerPrompt", studio.AnswerPrompt(untrusted.Of(task.Options[0].Label)))
	assertPrompt(t, "AnsweredNotice", studio.AnsweredNotice(task, untrusted.Of(task.Options[0].Label)))
	assertPrompt(t, "AskedPrompt", studio.AskedPrompt(task))
}

// fixedText are the builders that take no text an agent, a worker, the PM or the coordinator writes, with what they take.
var fixedText = map[string]string{
	"OwnerMessagePrompt":  "擁有者在工作室對話裡自己寫的話",
	"OwnerToWorkerPrompt": "擁有者在任務頁自己寫的話",
	"NotesPrompt":         "筆記檔的路徑",
	"ContinuePrompt":      "工作室資料夾與擁有者設定的專案",
	"AskAgainPrompt":      "工作室資料夾與擁有者設定的專案",
	"ReopenedPrompt":      "工作室資料夾與擁有者設定的專案",
	"ProjectsNotice":      "工作室資料夾與擁有者設定的專案",
	"SaidTime":            "時間",
	"HandoverSummary":     "PM 開了幾件任務、轉給幾件任務",
}

// Feature: 工作室 prompt 擋得住偽造的標記
//
//	Scenario: 每一個組工作室 prompt 的函式都在注入測試的表裡，或標明它不收別人寫的文字
//	  Given prompts.go、handover.go、resume.go、access.go、stop.go 裡每一個只回傳 string 的公開函式
//	  When 對照 injectedPrompts 的名稱與 fixedText
//	  Then 每一個都在其中一邊
func Test_StudioPrompts_EveryBuilderIsChecked(t *testing.T) {
	covered := map[string]bool{}
	for name := range injectedPrompts(untrustedtest.Payload) {
		builder, _, _ := strings.Cut(name, " ")
		covered[builder] = true
	}
	fileSet := token.NewFileSet()
	for _, file := range []string{"prompts.go", "handover.go", "resume.go", "access.go", "stop.go"} {
		parsed, err := parser.ParseFile(fileSet, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, declaration := range parsed.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function.Recv != nil || !function.Name.IsExported() || function.Type.Results == nil || len(function.Type.Results.List) != 1 {
				continue
			}
			if result, ok := function.Type.Results.List[0].Type.(*ast.Ident); !ok || result.Name != "string" {
				continue
			}
			if name := function.Name.Name; !covered[name] && fixedText[name] == "" {
				t.Errorf("%s (%s) is neither in injectedPrompts nor in fixedText", name, file)
			}
		}
	}
}

// stringArguments are the builders that take a string or []string argument, with what those arguments hold; text an
// agent, a worker, the PM or the coordinator writes comes as an untrusted.Text or inside a Task, Message or Notice.
var stringArguments = map[string]string{
	"PMOpeningPrompt":     "工作室名稱（擁有者設定）、筆記檔路徑；流程 skill 名稱是工作室資料夾裡的資料夾名稱，在注入測試表裡",
	"OwnerToWorkerPrompt": "擁有者在任務頁自己寫的話",
	"OwnerSpokeNotice":    "擁有者在任務頁自己寫的話",
	"ReopenedNotice":      "擁有者在任務頁自己寫的話",
	"NotesPrompt":         "筆記檔的路徑",
}

// Feature: 工作室 prompt 擋得住偽造的標記
//
//	Scenario: 組工作室 prompt 的函式收 string 參數時，要標明那是誰寫的
//	  Given prompts.go、handover.go、resume.go、access.go、stop.go 裡每一個回傳 string 的公開函式
//	  When 看它的參數型別
//	  Then 有 string 或 []string 參數的函式都在 stringArguments 裡
func Test_StudioPrompts_StringArgumentsAreNamed(t *testing.T) {
	fileSet := token.NewFileSet()
	for _, file := range []string{"prompts.go", "handover.go", "resume.go", "access.go", "stop.go"} {
		parsed, err := parser.ParseFile(fileSet, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, declaration := range parsed.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function.Recv != nil || !function.Name.IsExported() || function.Type.Results == nil || len(function.Type.Results.List) != 1 {
				continue
			}
			if result, ok := function.Type.Results.List[0].Type.(*ast.Ident); !ok || result.Name != "string" {
				continue
			}
			for _, parameter := range function.Type.Params.List {
				kind := parameter.Type
				if list, isList := kind.(*ast.ArrayType); isList {
					kind = list.Elt
				}
				if name, isName := kind.(*ast.Ident); isName && name.Name == "string" && stringArguments[function.Name.Name] == "" {
					t.Errorf("%s (%s) takes a string argument and is not in stringArguments", function.Name.Name, file)
				}
			}
		}
	}
}
