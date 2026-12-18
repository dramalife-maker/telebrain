package studio_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"telebrain/domain/agent"
	"telebrain/domain/project"
	studiodomain "telebrain/domain/studio"
	"telebrain/services/mcp"
)

// Feature: 工作室工具與權限
//
//	Scenario: 窗口的 token 能呼叫 studio_spawn、studio_report，呼叫 send_message 與 studio_event 失敗；worker 的 token 只能 studio_event，呼叫 studio_spawn 失敗
//	  Given 一個窗口與它開的 worker
//	  When 窗口呼叫 send_message、worker 呼叫 studio_spawn
//	  Then 兩個都是錯誤，沒有訊息送出、沒有第二個 worker
//
// spectra-scenario: studios / Worker cannot spawn
// spectra-scenario: studios / Window cannot send messages
func Test_Manager_ToolsFollowTheRole(t *testing.T) {
	h := newHarness(t)
	var spawned, sent, workerSpawn string
	h.useScripts(func(session *fakeSession, ctx context.Context, _ string) error {
		spawned = h.call(session, "studio_spawn", `{"task":"列出 TODO"}`)
		sent = h.call(session, "send_message", `{"chat_id":"1","text":"hi"}`)
		return session.hold(ctx, nil)
	}, func(session *fakeSession, ctx context.Context, _ string) error {
		workerSpawn = h.call(session, "studio_spawn", `{"task":"再開一個"}`)
		return session.hold(ctx, nil)
	})
	_, window := h.assign("整理 TODO")

	h.waitFor("the worker to try", func() bool { return workerSpawn != "" })

	if !strings.Contains(spawned, "已開") || !strings.Contains(sent, `"error"`) || !strings.Contains(workerSpawn, `"error"`) {
		t.Fatalf("spawned %s, sent %s, worker spawn %s", spawned, sent, workerSpawn)
	}
	if workers := h.workers(window.StudioID); len(workers) != 1 || h.backend.count() != 2 {
		t.Fatalf("workers %+v, sessions %d", workers, h.backend.count())
	}
}

// Feature: 工作室工具與權限
//
//	Scenario: 閘門跟排程一樣：窗口與 worker 只能呼叫自己角色的 telebrain 工具，其他 telebrain 工具是保留標題一律拒絕；寫檔限工作室資料夾與工作室的可寫專案；沒有可寫專案不能執行指令
//	  Given 一個窗口與它開的 worker，工作室沒有專案
//	  When 對兩者的閘門問各種請求，再讓專案清單裡出現一個可寫專案（不在工作室的專案裡）
//	  Then 窗口：studio_spawn、studio_report 允許，send_message、studio_event、mytodo_add 拒絕；worker：studio_event 允許，studio_spawn、send_message 拒絕；agent home 裡寫檔允許、外面拒絕、可寫專案裡允許；沒有可寫專案時指令拒絕、有就允許；讀檔允許
//
// spectra-scenario: studios / Worker cannot spawn
// spectra-scenario: studios / Window cannot send messages
func Test_Manager_GateIsTheOneOfASchedule(t *testing.T) {
	h := newHarness(t)
	var answer string
	h.useScripts(spawnOnce(h, `{"task":"列出 TODO"}`, &answer), nil)
	h.assign("整理 TODO")
	windowGate := h.waitSession(1).options.Gate
	h.waitFor("the worker", func() bool { return h.backend.count() == 2 })
	workerGate := h.backend.session(2).options.Gate
	ctx := context.Background()
	tool := func(name string) agent.PermissionAsk {
		return agent.PermissionAsk{Kind: "other", Title: "mcp__telebrain__" + name}
	}
	inside := agent.PermissionAsk{Kind: "edit", Title: "Write", Paths: []string{h.dataDir + `\studios\1\notes.md`}}
	outside := agent.PermissionAsk{Kind: "edit", Title: "Write", Paths: []string{`C:\elsewhere\notes.md`}}
	command := agent.PermissionAsk{Kind: "execute", Title: "dir", Command: "dir"}
	read := agent.PermissionAsk{Kind: "read", Title: "Read", Paths: []string{`C:\elsewhere\notes.md`}}

	got := map[string]bool{
		"window spawn": windowGate.Allow(ctx, tool("studio_spawn")), "window report": windowGate.Allow(ctx, tool("studio_report")),
		"window send_message": windowGate.Allow(ctx, tool("send_message")), "window event": windowGate.Allow(ctx, tool("studio_event")), "window todo": windowGate.Allow(ctx, tool("mytodo_add")),
		"worker event": workerGate.Allow(ctx, tool("studio_event")), "worker spawn": workerGate.Allow(ctx, tool("studio_spawn")), "worker send_message": workerGate.Allow(ctx, tool("send_message")),
		"write inside home": windowGate.Allow(ctx, inside), "write outside": windowGate.Allow(ctx, outside), "read": workerGate.Allow(ctx, read), "command without a project": workerGate.Allow(ctx, command),
	}
	h.projects.projects = []project.Project{{ID: 1, Enabled: true, Writable: true, Path: `C:\writable`}}
	got["command with a project the studio does not have"] = workerGate.Allow(ctx, command)
	got["write in a project the studio does not have"] = workerGate.Allow(ctx, agent.PermissionAsk{Kind: "edit", Title: "Write", Paths: []string{`C:\writable\a.md`}})

	want := map[string]bool{
		"window spawn": true, "window report": true, "window send_message": false, "window event": false, "window todo": false,
		"worker event": true, "worker spawn": false, "worker send_message": false,
		"write inside home": true, "write outside": false, "read": true, "command without a project": false,
		"command with a project the studio does not have": false, "write in a project the studio does not have": false,
	}
	for name, allowed := range want {
		if got[name] != allowed {
			t.Errorf("%s = %v, want %v", name, got[name], allowed)
		}
	}
}

// Feature: 工作室工具與權限
//
//	Scenario: 窗口與 worker 的 token 在 session 結束後失效：窗口交回報結束後兩把都失效
//	  Given 一個窗口與它開的 worker，兩把 token 都有效
//	  When 窗口交回報、回合結束
//	  Then 窗口與 worker 都結束，兩把 token 都不再有效
//
// spectra-scenario: studios / A run token is revoked
func Test_Manager_TokensEndWithTheirSessions(t *testing.T) {
	h := newHarness(t)
	h.useScripts(spawnThenWait(h, `{"task":"列出 TODO"}`), nil)
	_, window := h.assign("整理 TODO")
	windowSession := h.waitSession(1)
	h.waitFor("the worker", func() bool { return h.backend.count() == 2 })
	windowToken, workerToken := windowSession.options.MCPServers[0].Token, h.backend.session(2).options.MCPServers[0].Token
	if !h.runs.Known(windowToken) || !h.runs.Known(workerToken) {
		t.Fatal("a token is not valid while its session runs")
	}

	h.call(windowSession, "studio_report", reportArguments)
	h.waitEnded(window.ID)

	h.waitFor("the tokens to end", func() bool { return !h.runs.Known(windowToken) && !h.runs.Known(workerToken) })
}

// Feature: 窗口開 worker
//
//	Scenario: spawn 帶模型與強度時 worker 照它開；沒帶就用全域設定；worker 在工作室資料夾、第一個 prompt 帶任務；寫 started 事件；回合記為 studio_worker
//	  Given 窗口呼叫 studio_spawn 兩次（一次帶 sonnet 與 low，一次什麼都不帶）
//	  When worker 開起來
//	  Then 第一個 worker 的模型 sonnet、強度 low，第二個不指定（交給 Provider 的預設）；工作資料夾是 studios/1；第一個 prompt 含任務；事件有 started；回合用途 studio_worker 且帶工作室
//
// spectra-scenario: studios / Worker with its own model
func Test_Spawn_OpensWorkersWithTheirModels(t *testing.T) {
	h := newHarness(t)
	var first, second string
	var once sync.Once
	h.useScripts(func(session *fakeSession, ctx context.Context, _ string) error {
		once.Do(func() {
			first = h.call(session, "studio_spawn", `{"task":"列出 TODO","model":"sonnet","effort":"low"}`)
			second = h.call(session, "studio_spawn", `{"task":"再做一件"}`)
		})
		return session.hold(ctx, nil)
	}, nil)
	studio, window := h.assign("整理 TODO")

	h.waitFor("two workers", func() bool { return h.backend.count() == 3 })
	one, two := h.backend.session(2), h.backend.session(3)
	h.waitFor("the worker prompts", func() bool { return len(one.promptTexts()) == 1 && len(two.promptTexts()) == 1 })

	if !strings.Contains(first, "已開") || !strings.Contains(second, "已開") {
		t.Fatalf("answers %s / %s", first, second)
	}
	if *one.options.Model != "sonnet" || *one.options.Effort != "low" || two.options.Model != nil || two.options.Effort != nil {
		t.Errorf("models %v %v / %v %v", *one.options.Model, *one.options.Effort, two.options.Model, two.options.Effort)
	}
	folder := h.dataDir + `\studios\1`
	if one.options.Cwd != folder || two.options.Cwd != folder || !strings.Contains(one.promptTexts()[0], "列出 TODO") {
		t.Errorf("cwd %q, prompt %q", one.options.Cwd, one.promptTexts())
	}
	workers := h.workers(studio.ID)
	if len(workers) != 2 || workers[0].ParentID == nil || *workers[0].ParentID != window.ID || workers[0].Task != "列出 TODO" || workers[0].Model != "sonnet" {
		t.Fatalf("workers %+v", workers)
	}
	h.waitFor("the started event", func() bool { return slices.Contains(h.kinds(workers[0].ID), studiodomain.EventStarted) })
	one.mutex.Lock()
	kind, ref := one.kinds[0], one.studios[0]
	one.mutex.Unlock()
	if kind != agent.RunStudioWorker || ref.ID != studio.ID || ref.Name != "整理" {
		t.Errorf("worker turn %q, studio %+v", kind, ref)
	}
}

// Feature: 窗口開 worker
//
//	Scenario: 不在已啟用清單的模型與不合格的強度被拒，錯誤點名被拒的值；沒有開 worker
//	  Given 窗口呼叫 studio_spawn
//	  When 帶模型 gpt-9；帶強度「low;rm」；任務空白
//	  Then 三個都是錯誤，前兩個的錯誤含被拒的值；沒有 worker
//
// spectra-scenario: studios / Unknown model is refused
func Test_Spawn_RefusesWhatIsNotAllowed(t *testing.T) {
	h := newHarness(t)
	var answers []string
	var once sync.Once
	h.useScripts(func(session *fakeSession, ctx context.Context, _ string) error {
		once.Do(func() {
			answers = append(answers,
				h.call(session, "studio_spawn", `{"task":"x","model":"gpt-9"}`),
				h.call(session, "studio_spawn", `{"task":"x","effort":"low;rm"}`),
				h.call(session, "studio_spawn", `{"task":"  "}`))
		})
		return session.hold(ctx, nil)
	}, nil)
	studio, _ := h.assign("整理 TODO")

	h.waitFor("the answers", func() bool { return len(answers) == 3 })

	if !strings.Contains(answers[0], "gpt-9") || !strings.Contains(answers[1], "low;rm") || !strings.Contains(answers[2], "任務") {
		t.Fatalf("answers %v", answers)
	}
	for _, answer := range answers {
		if !strings.Contains(answer, `"isError":true`) {
			t.Errorf("not marked as a failure: %s", answer)
		}
	}
	if len(h.workers(studio.ID)) != 0 || h.backend.count() != 1 {
		t.Errorf("workers %+v, sessions %d", h.workers(studio.ID), h.backend.count())
	}
}

// Feature: 上限
//
//	Scenario: 一個工作室同時最多 2 個 worker，第三個被拒並點名 worker 上限；同時兩次 spawn 撞上剩下的一個名額，只成功一個
//	  Given 窗口已有一個 worker，上限 2 個 worker
//	  When 窗口同時呼叫兩次 studio_spawn，之後第三個
//	  Then 恰好一次成功；失敗的與之後的都說 worker 上限
//
// spectra-scenario: studios / Third worker is refused
func Test_Spawn_WorkerLimit(t *testing.T) {
	h := newHarness(t, func(options *harnessOptions) { options.limits = studiodomain.Limits{Sessions: 10, WorkersPerStudio: 2} })
	var answers []string
	var mutex sync.Mutex
	var once sync.Once
	h.useScripts(func(session *fakeSession, ctx context.Context, _ string) error {
		once.Do(func() {
			h.call(session, "studio_spawn", `{"task":"第一個"}`)
			var group sync.WaitGroup
			start := make(chan struct{})
			for range 2 {
				group.Add(1)
				go func() {
					defer group.Done()
					<-start
					answer := h.call(session, "studio_spawn", `{"task":"同時"}`)
					mutex.Lock()
					answers = append(answers, answer)
					mutex.Unlock()
				}()
			}
			close(start)
			group.Wait()
			mutex.Lock()
			answers = append(answers, h.call(session, "studio_spawn", `{"task":"第三個"}`))
			mutex.Unlock()
		})
		return session.hold(ctx, nil)
	}, nil)
	studio, _ := h.assign("整理 TODO")

	h.waitFor("the answers", func() bool { mutex.Lock(); defer mutex.Unlock(); return len(answers) == 3 })

	mutex.Lock()
	defer mutex.Unlock()
	succeeded, refused := 0, 0
	for _, answer := range answers {
		switch {
		case strings.Contains(answer, "已開"):
			succeeded++
		case strings.Contains(answer, "worker 上限"):
			refused++
		}
	}
	if succeeded != 1 || refused != 2 || len(h.workers(studio.ID)) != 2 {
		t.Fatalf("succeeded %d, refused %d, answers %v, workers %d", succeeded, refused, answers, len(h.workers(studio.ID)))
	}
}

var _ = mcp.ServerName
