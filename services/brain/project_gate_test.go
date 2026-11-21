package brain_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"telebrain/domain/agent"
	"telebrain/domain/project"
	"telebrain/domain/session"
	"telebrain/services/brain"
)

const sendMessageTitle = "mcp__telebrain__send_message"

// recordingAudit is the audit log writer of the gates.
type recordingAudit struct {
	mutex sync.Mutex
	lines []string
}

func (audit *recordingAudit) Handle(_ context.Context, content string) error {
	audit.mutex.Lock()
	defer audit.mutex.Unlock()
	audit.lines = append(audit.lines, content)
	return nil
}

func (audit *recordingAudit) snapshot() []string {
	audit.mutex.Lock()
	defer audit.mutex.Unlock()
	return append([]string(nil), audit.lines...)
}

// Feature: 專案權限閘門
//
//	Scenario: 唯讀專案拒絕寫入並寫稽核，讀取與執行指令放行；可寫專案全放行；白名單 MCP 一律放行（go-task-close-topics: Project writable gate parity）
//	  Given 唯讀專案與可寫專案的閘門，白名單含 mcp__telebrain__send_message
//	  When 各種工具種類與標題的請求
//	  Then 唯讀專案的 edit／delete／move／other 被拒並寫「[大腦越權被拒] <種類> <標題>」，read／search／fetch／think／execute 放行；可寫專案全部放行且不寫稽核；白名單標題在唯讀專案也放行
func Test_ProjectGate_Table(t *testing.T) {
	tests := []struct {
		name      string
		writable  bool
		ask       agent.PermissionAsk
		want      bool
		wantAudit string
	}{
		{name: "read-only reads", ask: agent.PermissionAsk{Kind: "read", Title: "cat a.go"}, want: true},
		{name: "read-only searches", ask: agent.PermissionAsk{Kind: "search", Title: "grep x"}, want: true},
		{name: "read-only fetches", ask: agent.PermissionAsk{Kind: "fetch", Title: "https://example.com"}, want: true},
		{name: "read-only thinks", ask: agent.PermissionAsk{Kind: "think", Title: "plan"}, want: true},
		{name: "read-only executes", ask: agent.PermissionAsk{Kind: "execute", Title: "go test ./..."}, want: true},
		{name: "read-only edits", ask: agent.PermissionAsk{Kind: "edit", Title: "a.go"}, wantAudit: "[大腦越權被拒] edit a.go"},
		{name: "read-only deletes", ask: agent.PermissionAsk{Kind: "delete", Title: "a.go"}, wantAudit: "[大腦越權被拒] delete a.go"},
		{name: "read-only moves", ask: agent.PermissionAsk{Kind: "move", Title: "a.go b.go"}, wantAudit: "[大腦越權被拒] move a.go b.go"},
		{name: "read-only unknown kind", ask: agent.PermissionAsk{Kind: "other", Title: "mcp__other__tool"}, wantAudit: "[大腦越權被拒] other mcp__other__tool"},
		{name: "read-only whitelisted title", ask: agent.PermissionAsk{Kind: "other", Title: sendMessageTitle}, want: true},
		{name: "writable edits", writable: true, ask: agent.PermissionAsk{Kind: "edit", Title: "a.go"}, want: true},
		{name: "writable executes", writable: true, ask: agent.PermissionAsk{Kind: "execute", Title: "rm -rf build"}, want: true},
		{name: "writable unknown kind", writable: true, ask: agent.PermissionAsk{Kind: "other", Title: "x"}, want: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			audit := &recordingAudit{}
			gate := brain.NewProjectGate(project.Project{Name: "alpha", Writable: testCase.writable}, []string{sendMessageTitle}, audit)

			got := gate.Allow(t.Context(), testCase.ask)

			lines := audit.snapshot()
			wantLines := 0
			if testCase.wantAudit != "" {
				wantLines = 1
			}
			if got != testCase.want || len(lines) != wantLines || (wantLines == 1 && lines[0] != testCase.wantAudit) {
				t.Fatalf("Allow = %v, audit %q", got, lines)
			}
		})
	}
}

// Feature: 專案權限閘門
//
//	Scenario: 沒有稽核寫入器或稽核寫入失敗時，拒絕仍然成立（go-task-close-topics: Project writable gate parity）
//	  Given 沒有稽核寫入器的唯讀專案閘門
//	  When 要求寫入
//	  Then 被拒絕，不 panic
func Test_ProjectGate_DeniesWithoutAuditWriter(t *testing.T) {
	gate := brain.NewProjectGate(project.Project{Name: "alpha"}, nil, nil)

	if gate.Allow(t.Context(), agent.PermissionAsk{Kind: "edit", Title: "a.go"}) {
		t.Fatal("a write on a read-only project was allowed")
	}
}

// gateOf returns the permission gate of the index-th agent session.
func gateOf(fixture *projectFixture, index int) agent.PermissionGate {
	fixture.backend.mutex.Lock()
	defer fixture.backend.mutex.Unlock()
	return fixture.backend.sessions[index].options.Gate
}

// Feature: 專案權限閘門套用
//
//	Scenario: 綁定專案的 session 不論怎麼開都用專案閘門：/project switch、resume、/task（go-task-close-topics: Project writable gate parity）
//	  Given 唯讀專案 alpha、可寫專案 beta，與沒有專案的 session
//	  When 切到 alpha、再切到 beta、再切到 none；resume 一個綁 alpha 的紀錄；/task 擷取到 alpha
//	  Then alpha 的 session 拒絕寫入並寫稽核、放行執行指令；beta 的 session 放行寫入；none 回到全域閘門（寫入放行、不寫稽核）；resume 的 session 與 /task 開的 session 都拒絕寫入
func Test_Brain_SessionsUseTheProjectGate(t *testing.T) {
	fixture := newProjectFixture(t, nil)
	write, execute := agent.PermissionAsk{Kind: "edit", Title: "a.go"}, agent.PermissionAsk{Kind: "execute", Title: "ls"}
	_ = fixture.brain.Handle(t.Context(), message("ping"))

	_ = fixture.brain.SwitchProject(t.Context(), "1001", nil, "alpha")
	alphaWrite, alphaExecute := gateOf(fixture, 1).Allow(t.Context(), write), gateOf(fixture, 1).Allow(t.Context(), execute)
	auditAfterAlpha := fixture.audit.snapshot()
	_ = fixture.brain.SwitchProject(t.Context(), "1001", nil, "beta")
	betaWrite := gateOf(fixture, 2).Allow(t.Context(), write)
	_ = fixture.brain.SwitchProject(t.Context(), "1001", nil, "none")
	noneWrite := gateOf(fixture, 3).Allow(t.Context(), write)
	auditAfterNone := fixture.audit.snapshot()

	if alphaWrite || !alphaExecute || len(auditAfterAlpha) != 1 || auditAfterAlpha[0] != "[大腦越權被拒] edit a.go" {
		t.Fatalf("alpha: write %v execute %v audit %q", alphaWrite, alphaExecute, auditAfterAlpha)
	}
	if !betaWrite || !noneWrite || len(auditAfterNone) != 1 {
		t.Fatalf("beta write %v, none write %v, audit %q", betaWrite, noneWrite, auditAfterNone)
	}

	topic := "11"
	_ = fixture.sessions.Upsert(t.Context(), session.Record{ChatID: "1001", ThreadID: &topic, AgentSessionID: "acp-old", Agent: text("fake"), ProjectID: &fixture.alpha.ID}, time.Now())
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))
	resumedIndex := fixture.sessionCount() - 1
	resumedWrite := gateOf(fixture, resumedIndex).Allow(t.Context(), write)

	fixture.answerExtraction(`{"project": "alpha", "title": "修登入"}`)
	_ = fixture.brain.OpenTask(t.Context(), "1001", taskDescription, nil)
	fixture.brain.Wait()
	taskWrite := gateOf(fixture, fixture.sessionCount()-1).Allow(t.Context(), write)

	if len(fixture.backend.resumed) != 1 || resumedWrite || taskWrite {
		t.Fatalf("resumed %v: write %v, task write %v", fixture.backend.resumed, resumedWrite, taskWrite)
	}
}
