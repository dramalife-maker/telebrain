package studio

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// statechartFile is the golden file of the task statechart; UPDATE_STATECHART=1 rewrites it from TaskTransitions.
var statechartFile = filepath.Join("..", "..", "docs", "subsystems", "studio-task-states.md")

// statechartID is the Mermaid id of a state; the states before and after a task exists are [*].
func statechartID(state TaskState) string {
	if state == TaskStateNew {
		return "[*]"
	}
	return string(state)
}

// everywhere are the events that take every state of TaskStates to the same state, written under the chart instead of
// as one arrow from each state.
func everywhere() map[TaskEvent]TaskState {
	found := map[TaskEvent]TaskState{}
	for _, event := range eventsInOrder() {
		targets := map[TaskState]bool{}
		from := map[TaskState]bool{}
		for _, transition := range TaskTransitions {
			if transition.Event == event {
				targets[transition.To] = true
				from[transition.From] = true
			}
		}
		if len(targets) != 1 || len(from) != len(TaskStates) {
			continue
		}
		if !slices.ContainsFunc(TaskStates, func(state TaskState) bool { return !from[state] }) {
			for to := range targets {
				found[event] = to
			}
		}
	}
	return found
}

// transitionLabel is the name of the event of a transition, with its guard in parentheses when it has one.
func transitionLabel(transition Transition) string {
	if transition.Guard == "" {
		return TaskEventNames[transition.Event]
	}
	return TaskEventNames[transition.Event] + "（" + transition.Guard + "）"
}

// eventsInOrder are the events in the order of their first transition.
func eventsInOrder() []TaskEvent {
	var events []TaskEvent
	for _, transition := range TaskTransitions {
		if !slices.Contains(events, transition.Event) {
			events = append(events, transition.Event)
		}
	}
	return events
}

// taskStatechart is the Markdown page of the task lifecycle: a Mermaid statechart with one arrow per pair of states
// (the names of its events joined), the events that apply from every state, and a table of every transition with the
// code that stores it.
func taskStatechart() string {
	var page []string
	page = append(page, "# 工作室任務狀態\n\n")
	page = append(page, "<!-- 由 domain/studio/lifecycle_test.go 從 domain/studio/lifecycle.go 的 TaskTransitions 產生，不要手改。改了表就跑 UPDATE_STATECHART=1 go test ./domain/studio -run Test_TaskStatechart_MatchesTheTable -->\n\n")
	page = append(page, "任務的狀態是存下來的 `status` 再依 worker session 有沒有結束、有沒有回報、擁有者有沒有標完成、是不是被重啟中斷細分（`studio.TaskStateOf`）。沒列在圖上的「狀態 × 事件」不會改變任務：寫入被拒或什麼都不變。`database/repository/studio_lifecycle_test.go` 從每個狀態對每個寫入跑一次，對照這張表。\n\n")
	page = append(page, "```mermaid\nstateDiagram-v2\n")
	for _, state := range TaskStates {
		page = append(page, "    state \""+TaskStateNames[state]+"\" as "+string(state)+"\n")
	}
	general := everywhere()
	type pair struct{ from, to TaskState }
	var pairs []pair
	labels := map[pair][]string{}
	for _, transition := range TaskTransitions {
		if _, skip := general[transition.Event]; skip {
			continue
		}
		key := pair{transition.From, transition.To}
		if _, seen := labels[key]; !seen {
			pairs = append(pairs, key)
		}
		if name := transitionLabel(transition); !slices.Contains(labels[key], name) {
			labels[key] = append(labels[key], name)
		}
	}
	for _, key := range pairs {
		page = append(page, "    "+statechartID(key.from)+" --> "+statechartID(key.to)+" : "+strings.Join(labels[key], " / ")+"\n")
	}
	page = append(page, "```\n\n")
	for _, event := range eventsInOrder() {
		if to, ok := general[event]; ok {
			page = append(page, "從任何狀態："+TaskEventNames[event]+" → "+TaskStateNames[to]+"。\n\n")
		}
	}
	page = append(page, "| 從 | 事件 | 條件 | 到 | 程式 |\n| --- | --- | --- | --- | --- |\n")
	for _, transition := range TaskTransitions {
		from := "（還沒有任務）"
		if transition.From != TaskStateNew {
			from = TaskStateNames[transition.From]
		}
		if _, ok := general[transition.Event]; ok && transition.From != TaskStates[0] {
			continue
		}
		if _, ok := general[transition.Event]; ok {
			from = "任何狀態"
		}
		page = append(page, "| "+from+" | "+TaskEventNames[transition.Event]+" | "+transition.Guard+" | "+TaskStateNames[transition.To]+" | `"+transition.Code+"` |\n")
	}
	return strings.Join(page, "")
}

// Feature: 工作室任務狀態圖
//
//	Scenario: docs 裡的狀態圖由狀態表產生，表改了沒重新產生就失敗
//	  Given domain/studio 的 TaskTransitions
//	  When 產生 Mermaid 狀態圖與轉換表
//	  Then 與 docs/subsystems/studio-task-states.md 一字不差；設 UPDATE_STATECHART=1 時改寫該檔；studios.md 連到它
func Test_TaskStatechart_MatchesTheTable(t *testing.T) {
	generated := taskStatechart()
	if os.Getenv("UPDATE_STATECHART") == "1" {
		if err := os.WriteFile(statechartFile, []byte(generated), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	stored, err := os.ReadFile(statechartFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ReplaceAll(string(stored), "\r\n", "\n") != generated {
		t.Errorf("%s 與 TaskTransitions 不一致；跑 UPDATE_STATECHART=1 go test ./domain/studio -run Test_TaskStatechart_MatchesTheTable 重新產生", statechartFile)
	}
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "subsystems", "studios.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), "studio-task-states.md") {
		t.Error("docs/subsystems/studios.md 沒有連到 studio-task-states.md")
	}
}

// Feature: 工作室任務狀態表
//
//	Scenario: 表裡每個狀態與事件都有名字，沒有重複的轉換，每個狀態都從開任務走得到，也都走得到刪除
//	  Given TaskTransitions
//	  When 檢查名字、重複與可達性
//	  Then 都成立；只有接續有兩個去處（排隊或回到等擁有者回答）
func Test_TaskTransitions_AreComplete(t *testing.T) {
	seen := map[Transition]bool{}
	for _, transition := range TaskTransitions {
		key := Transition{From: transition.From, Event: transition.Event, To: transition.To}
		if seen[key] {
			t.Errorf("duplicate transition %+v", key)
		}
		seen[key] = true
		if _, ok := TaskEventNames[transition.Event]; !ok {
			t.Errorf("event %q has no name", transition.Event)
		}
		for _, state := range []TaskState{transition.From, transition.To} {
			if _, ok := TaskStateNames[state]; !ok && state != TaskStateNew {
				t.Errorf("state %q has no name", state)
			}
		}
		if transition.Code == "" {
			t.Errorf("transition %+v names no code", key)
		}
		if next := NextTaskStates(transition.From, transition.Event); len(next) > 1 && transition.Event != TaskEventResume {
			t.Errorf("%s × %s goes to %v", transition.From, transition.Event, next)
		}
	}

	reached := map[TaskState]bool{TaskStateNew: true}
	for changed := true; changed; {
		changed = false
		for _, transition := range TaskTransitions {
			if reached[transition.From] && !reached[transition.To] {
				reached[transition.To], changed = true, true
			}
		}
	}
	for _, state := range append(slices.Clone(TaskStates), TaskStateDeleted) {
		if !reached[state] {
			t.Errorf("state %q cannot be reached from a new task", state)
		}
		if state != TaskStateDeleted && !TaskTransitionAllowed(state, TaskEventDelete, TaskStateDeleted) {
			t.Errorf("state %q cannot be deleted", state)
		}
	}
	if got := NextTaskStates(TaskStateInterrupted, TaskEventResume); !slices.Equal(got, []TaskState{TaskStateQueued, TaskStateWaitingNoWorker}) {
		t.Errorf("resume an interrupted task goes to %v", got)
	}
	if got := NextTaskStates(TaskStateCompleted, TaskEventStop); got != nil {
		t.Errorf("stop a completed task goes to %v", got)
	}
}

// Feature: 工作室任務狀態
//
//	Scenario: 生命週期狀態由存下的狀態、session 有沒有結束、完成時間與能不能接續推出
//	  Given 每種存下的狀態與事實的組合
//	  When 推生命週期狀態
//	  Then 如表
func Test_TaskStateOf(t *testing.T) {
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		task  Task
		facts TaskFacts
		want  TaskState
	}{
		{Task{Status: TaskQueued}, TaskFacts{}, TaskStateQueued},
		{Task{Status: TaskRunning}, TaskFacts{SessionOpen: true}, TaskStateRunning},
		{Task{Status: TaskRunning}, TaskFacts{}, TaskStateAwaitingReport},
		{Task{Status: TaskNeedsYou}, TaskFacts{SessionOpen: true}, TaskStateNeedsYou},
		{Task{Status: TaskNeedsYou}, TaskFacts{}, TaskStateWaitingNoWorker},
		{Task{Status: TaskDone}, TaskFacts{}, TaskStateReview},
		{Task{Status: TaskDone, CompletedAt: &now}, TaskFacts{}, TaskStateCompleted},
		{Task{Status: TaskFailed}, TaskFacts{}, TaskStateFailed},
		{Task{Status: TaskFailed}, TaskFacts{Resumable: true}, TaskStateInterrupted},
		{Task{Status: TaskStopped}, TaskFacts{}, TaskStateStopped},
	}
	for _, testCase := range cases {
		if got := TaskStateOf(testCase.task, testCase.facts); got != testCase.want {
			t.Errorf("TaskStateOf(%s, %+v) = %q, want %q", testCase.task.Status, testCase.facts, got, testCase.want)
		}
	}
}
