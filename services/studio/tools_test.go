package studio_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"telebrain/domain/agent"
	"telebrain/domain/project"
)

// Feature: 工具與權限
//
//	Scenario: 每個角色只能呼叫自己的 telebrain 工具，其他 telebrain 工具一律拒絕；寫檔限工作室資料夾與工作室的可寫專案；沒有可寫專案不能執行指令；讀檔允許
//	  Given 一個 PM、它開的任務的 worker、worker 開的子 worker，工作室沒有專案
//	  When 對三者的閘門問各種請求，再讓專案清單裡出現一個不屬於工作室的可寫專案
//	  Then PM 只允許 studio_say、studio_task_new、studio_task_send、studio_report；worker 只允許 studio_steps、studio_event、studio_ask_pm、studio_ask、studio_spawn；子 worker 只允許 studio_event；send_message 與 mytodo_add 都拒絕；工作室資料夾裡寫檔允許、外面與不屬於工作室的專案拒絕；指令一律拒絕；讀檔允許
//
// spectra-scenario: studios / PM cannot send messages
// spectra-scenario: studios / Worker cannot open a task
// spectra-scenario: studios / Sub-worker cannot spawn
func Test_Tools_GateFollowsTheRole(t *testing.T) {
	h := newHarness(t)
	h.useScripts(openTask(h, "開任務", `{"task":"整理 TODO"}`, &answers{}), func(session *fakeSession, ctx context.Context, _ string) error {
		h.call(session, "studio_spawn", `{"task":"子任務"}`)
		return session.hold(ctx, nil)
	}, holdTurn)
	created := h.newStudio("整理")
	h.say(created.ID, "開任務")
	pm, worker, sub := h.waitRole(rolePM, 1), h.waitWorker("整理 TODO"), h.waitWorker("子任務")
	ctx := context.Background()
	tool := func(name string) agent.PermissionAsk {
		return agent.PermissionAsk{Kind: "other", Title: "mcp__telebrain__" + name}
	}
	allowed := map[string][]string{
		"pm":     {"studio_say", "studio_task_new", "studio_task_send", "studio_report"},
		"worker": {"studio_steps", "studio_event", "studio_ask_pm", "studio_ask", "studio_spawn"},
		"sub":    {"studio_event"},
	}
	all := []string{"studio_say", "studio_task_new", "studio_task_send", "studio_report", "studio_steps", "studio_event", "studio_ask_pm", "studio_ask", "studio_spawn", "send_message", "mytodo_add"}
	gates := map[string]agent.PermissionGate{"pm": pm.options.Gate, "worker": worker.options.Gate, "sub": sub.options.Gate}
	for role, gate := range gates {
		for _, name := range all {
			want := strings.Contains(" "+strings.Join(allowed[role], " ")+" ", " "+name+" ")
			if got := gate.Allow(ctx, tool(name)); got != want {
				t.Errorf("%s %s = %v, want %v", role, name, got, want)
			}
		}
	}

	elsewhere := filepath.Join(t.TempDir(), "notes.md")
	writable := filepath.Join(t.TempDir(), "writable")
	h.projects.projects = []project.Project{{ID: 1, Enabled: true, Writable: true, Path: writable}}
	for role, gate := range gates {
		session := map[string]*fakeSession{"pm": pm, "worker": worker, "sub": sub}[role]
		got := map[string]bool{
			"write in the folder": gate.Allow(ctx, agent.PermissionAsk{Kind: "edit", Title: "Write", Paths: []string{filepath.Join(session.options.Cwd, "notes.md")}}),
			"write outside":       gate.Allow(ctx, agent.PermissionAsk{Kind: "edit", Title: "Write", Paths: []string{elsewhere}}),
			"write in a project":  gate.Allow(ctx, agent.PermissionAsk{Kind: "edit", Title: "Write", Paths: []string{filepath.Join(writable, "a.md")}}),
			"command":             gate.Allow(ctx, agent.PermissionAsk{Kind: "execute", Title: "ls", Command: "ls"}),
			"read":                gate.Allow(ctx, agent.PermissionAsk{Kind: "read", Title: "Read", Paths: []string{elsewhere}}),
		}
		want := map[string]bool{"write in the folder": true, "write outside": false, "write in a project": false, "command": false, "read": true}
		for name, value := range want {
			if got[name] != value {
				t.Errorf("%s %s = %v, want %v", role, name, got[name], value)
			}
		}
	}
}

// Feature: 工具與權限
//
//	Scenario: 角色以外的工具經 MCP 呼叫也是錯誤，沒有任何效果
//	  Given 一個 PM、它開的任務的 worker、worker 開的子 worker
//	  When PM 呼叫 send_message、worker 呼叫 studio_task_new、子 worker 呼叫 studio_spawn
//	  Then 三個都是錯誤；仍只有一件任務與一個子 worker
//
// spectra-scenario: studios / PM cannot send messages
// spectra-scenario: studios / Worker cannot open a task
// spectra-scenario: studios / Sub-worker cannot spawn
func Test_Tools_CallsOutsideTheRoleFail(t *testing.T) {
	h := newHarness(t)
	h.useScripts(openTask(h, "開任務", `{"task":"整理 TODO"}`, &answers{}), func(session *fakeSession, ctx context.Context, _ string) error {
		h.call(session, "studio_spawn", `{"task":"子任務"}`)
		return session.hold(ctx, nil)
	}, holdTurn)
	created := h.newStudio("整理")
	h.say(created.ID, "開任務")
	pm, worker, sub := h.waitRole(rolePM, 1), h.waitWorker("整理 TODO"), h.waitWorker("子任務")

	sent := h.call(pm, "send_message", `{"chat_id":"1","text":"hi"}`)
	opened := h.call(worker, "studio_task_new", `{"task":"另一件"}`)
	spawned := h.call(sub, "studio_spawn", `{"task":"孫任務"}`)

	for name, answer := range map[string]string{"PM send_message": sent, "worker studio_task_new": opened, "sub-worker studio_spawn": spawned} {
		if !strings.Contains(answer, `"error"`) {
			t.Errorf("%s answered %s", name, answer)
		}
	}
	if tasks := h.tasks(created.ID); len(tasks) != 1 || len(h.withRole(roleSub)) != 1 {
		t.Fatalf("tasks %+v, sub-workers %d", tasks, len(h.withRole(roleSub)))
	}
}

// Feature: 工具與權限
//
//	Scenario: 每個 session 的 token 在它結束時失效
//	  Given 一個 PM、它開的任務的 worker、worker 開的子 worker，三把 token 都有效
//	  When 擁有者停止任務，再重開 PM
//	  Then worker 與子 worker 的 token 先失效，PM 的 token 在重開後失效
//
// spectra-scenario: studios / Stop a task with a sub-worker
// spectra-scenario: studios / Restart the PM
func Test_Tools_TokensEndWithTheirSessions(t *testing.T) {
	h := newHarness(t)
	h.useScripts(openTask(h, "開任務", `{"task":"整理 TODO"}`, &answers{}), func(session *fakeSession, ctx context.Context, _ string) error {
		h.call(session, "studio_spawn", `{"task":"子任務"}`)
		return session.hold(ctx, nil)
	}, holdTurn)
	created := h.newStudio("整理")
	h.say(created.ID, "開任務")
	pm, worker, sub := h.waitRole(rolePM, 1), h.waitWorker("整理 TODO"), h.waitWorker("子任務")
	token := func(session *fakeSession) string { return session.options.MCPServers[0].Token }
	if !h.runs.Known(token(pm)) || !h.runs.Known(token(worker)) || !h.runs.Known(token(sub)) {
		t.Fatal("a token is not valid while its session runs")
	}

	if _, err := h.manager.StopTask(h.ctx, 1); err != nil {
		t.Fatal(err)
	}
	h.waitFor("the task tokens to end", func() bool { return !h.runs.Known(token(worker)) && !h.runs.Known(token(sub)) })
	pmAfterStop := h.runs.Known(token(pm))
	if _, err := h.manager.RestartPM(h.ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	h.waitFor("the PM token to end", func() bool { return !h.runs.Known(token(pm)) })

	if !pmAfterStop {
		t.Error("stopping the task ended the PM token")
	}
}
