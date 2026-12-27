package mcp

import (
	"context"
	"slices"
	"strings"
	"testing"

	"telebrain/domain/relay"
)

// fakeCoordinator records the calls of the coordinator studio tools.
type fakeCoordinator struct {
	sent  []StudioSendArguments
	tasks []StudioTasksArguments
	stops []StudioStopArguments
}

func (coordinator *fakeCoordinator) StudioList(context.Context) string { return "W-1 整理" }

func (coordinator *fakeCoordinator) StudioTasks(_ context.Context, arguments StudioTasksArguments) string {
	coordinator.tasks = append(coordinator.tasks, arguments)
	return "#1"
}

func (coordinator *fakeCoordinator) StudioSend(_ context.Context, arguments StudioSendArguments) string {
	coordinator.sent = append(coordinator.sent, arguments)
	return "已轉交"
}

func (coordinator *fakeCoordinator) StudioStop(_ context.Context, arguments StudioStopArguments) string {
	coordinator.stops = append(coordinator.stops, arguments)
	return "已停止"
}

// Feature: 協調者的工作室工具
//
//	Scenario: 常駐大腦有 studio_list、studio_tasks、studio_send、studio_stop；收件匣討論、排程、心跳與簡報都沒有，直接呼叫也被拒；編號照實體編號讀
//	  Given 帶工作室的工具伺服器
//	  When 常駐大腦、討論、排程、心跳、簡報各自 tools/list，討論與排程呼叫 studio_send 與 studio_stop，大腦以 W-1 與 H-12 呼叫 studio_send、以 W-1 呼叫 studio_tasks，再以 S-3 呼叫 studio_send
//	  Then 只有大腦清單有四個工具；被拒的呼叫沒有送到工作室；大腦的呼叫收到整數編號；別種編號回錯誤；studio_send 的說明叫大腦請擁有者按通知的按鈕回答，不轉交答案
//
// spectra-scenario: studios / Advice discussion cannot hand work over
// spectra-scenario: studios / Question on a handed-over task
func Test_CoordinatorStudioTools_OnlyTheResidentBrain(t *testing.T) {
	runs := NewRunRegistry()
	coordinator := &fakeCoordinator{}
	handler := NewHandler(nil, NewMessageTools(relay.New()), nil, nil, nil, nil, nil, runs, coordinator)
	discussion, endDiscussion := runs.BeginDiscussion(7)
	defer endDiscussion()
	scheduled, endScheduled := runs.BeginScheduled()
	defer endScheduled()
	beating, endBeating := runs.BeginHeartbeat()
	defer endBeating()
	briefing, endBriefing := runs.BeginBriefing()
	defer endBriefing()

	described := postAs(t, handler, "main-token", listRequest)
	for _, want := range []string{"worker 的問題只有擁有者能回答，而且要在 Mini App 或控制台的「工作室」回答", "請他按「工作室有決定在等你」那則通知的按鈕，不要把他的話當成答案轉交"} {
		if !strings.Contains(described, want) {
			t.Errorf("no tool says %q", want)
		}
	}
	brain := toolNames(t, described)
	for name, token := range map[string]string{"discussion": discussion, "scheduled": scheduled, "heartbeat": beating, "briefing": briefing} {
		for _, tool := range toolNames(t, postAs(t, handler, token, listRequest)) {
			if slices.Contains(CoordinatorStudioTools(), tool) {
				t.Errorf("%s is offered %s", name, tool)
			}
		}
		answer := postAs(t, handler, token, callRequest("studio_send", `{"studio_id":"W-1","owner_message_ids":["H-12"]}`))
		if !strings.Contains(answer, `"error"`) && !strings.Contains(answer, `"isError":true`) {
			t.Errorf("%s called studio_send: %s", name, answer)
		}
		answer = postAs(t, handler, token, callRequest("studio_stop", `{"task_id":42,"owner_message_ids":["H-12"]}`))
		if !strings.Contains(answer, `"error"`) && !strings.Contains(answer, `"isError":true`) {
			t.Errorf("%s called studio_stop: %s", name, answer)
		}
	}
	for _, tool := range CoordinatorStudioTools() {
		if !slices.Contains(brain, tool) {
			t.Errorf("the brain is not offered %s", tool)
		}
	}
	sent := postAs(t, handler, "main-token", callRequest("studio_send", `{"studio_id":"W-1","text":"補充","owner_message_ids":["H-12",13]}`))
	listed := postAs(t, handler, "main-token", callRequest("studio_tasks", `{"studio_id":"W-1"}`))
	wrong := postAs(t, handler, "main-token", callRequest("studio_send", `{"studio_id":"S-3","owner_message_ids":["H-12"]}`))

	if len(coordinator.sent) != 1 || coordinator.sent[0].StudioID != 1 || !slices.Equal(coordinator.sent[0].OwnerMessageIDs, []int64{12, 13}) || coordinator.sent[0].Text != "補充" ||
		!strings.Contains(sent, "已轉交") {
		t.Errorf("sent %+v %s", coordinator.sent, sent)
	}
	if len(coordinator.tasks) != 1 || coordinator.tasks[0].StudioID != 1 || !strings.Contains(listed, "#1") {
		t.Errorf("tasks %+v %s", coordinator.tasks, listed)
	}
	stopped := postAs(t, handler, "main-token", callRequest("studio_stop", `{"task_id":42,"owner_message_ids":["H-12"]}`))
	if len(coordinator.stops) != 1 || coordinator.stops[0].TaskID != 42 || !slices.Equal(coordinator.stops[0].OwnerMessageIDs, []int64{12}) || !strings.Contains(stopped, "已停止") {
		t.Errorf("stops %+v %s", coordinator.stops, stopped)
	}
	if !strings.Contains(wrong, "S-3 是排程編號") {
		t.Errorf("wrong kind %s", wrong)
	}
}
