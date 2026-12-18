package mcp

import (
	"context"
	"slices"

	"github.com/google/jsonschema-go/jsonschema"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// StudioSpawnArguments are the arguments of studio_spawn; a nil model or effort was omitted.
type StudioSpawnArguments struct {
	Task   string  `json:"task"`
	Model  *string `json:"model"`
	Effort *string `json:"effort"`
}

// StudioReportArguments are the arguments of studio_report.
type StudioReportArguments struct {
	Conclusion    string   `json:"conclusion"`
	Summary       string   `json:"summary"`
	Blocker       string   `json:"blocker"`
	NeedsDecision bool     `json:"needs_decision"`
	Evidence      []string `json:"evidence"`
}

// StudioEventArguments are the arguments of studio_event.
type StudioEventArguments struct {
	Kind    string `json:"kind"`
	Summary string `json:"summary"`
}

// StudioWindowRun is what the token of a studio window reaches: its two tools, bound to that window session. A tool
// answers with the text the agent reads; a refusal starts with 錯誤：.
type StudioWindowRun struct {
	Spawn  func(ctx context.Context, arguments StudioSpawnArguments) string
	Report func(ctx context.Context, arguments StudioReportArguments) string
}

// StudioWorkerRun is what the token of a studio worker reaches: studio_event, bound to that worker session.
type StudioWorkerRun struct {
	Event func(ctx context.Context, arguments StudioEventArguments) string
}

// BeginStudioWindow issues the token of a studio window; end revokes it and may be called more than once.
func (registry *RunRegistry) BeginStudioWindow(run StudioWindowRun) (token string, end func()) {
	return registry.begin(Run{StudioWindow: &run})
}

// BeginStudioWorker issues the token of a studio worker; end revokes it and may be called more than once.
func (registry *RunRegistry) BeginStudioWorker(run StudioWorkerRun) (token string, end func()) {
	return registry.begin(Run{StudioWorker: &run})
}

// StudioWindowTools are every tool a studio window is offered.
func StudioWindowTools() []string { return []string{"studio_spawn", "studio_report"} }

// StudioWorkerTools are every tool a studio worker is offered.
func StudioWorkerTools() []string { return []string{"studio_event"} }

// StudioReservedTools are the telebrain tools a session that is offered role may not call: every other tool of the
// server, the tools of the other studio role included.
func StudioReservedTools(role []string) []string {
	var reserved []string
	for _, name := range slices.Concat(ToolNames(), StudioWindowTools(), StudioWorkerTools()) {
		if !slices.Contains(role, name) && !slices.Contains(reserved, name) {
			reserved = append(reserved, name)
		}
	}
	return reserved
}

// studioWindowServer offers the tools of StudioWindowTools and no other.
func studioWindowServer(version string, run StudioWindowRun) *sdkmcp.Server {
	server := &toolServer{server: sdkmcp.NewServer(&sdkmcp.Implementation{Name: ServerName, Version: version}, nil), allow: allowOnly(StudioWindowTools()), markFailures: true}
	if run.Spawn != nil {
		register(server, "studio_spawn", "開一個 worker 去做事。worker 做完或卡住會主動把事件推給你，你不用輪詢。同時最多 2 個 worker；超過會回錯誤。",
			objectSchema([]string{"task"},
				property{"task", stringSchema("交給 worker 的任務，1 到 2000 字；要自成一體，worker 看不到這段對話。")},
				property{"model", stringSchema("可選；worker 的模型，必須是已啟用的 claude-code 模型。省略用 AI Provider 的預設。")},
				property{"effort", stringSchema("可選；worker 的強度。省略用 AI Provider 的預設。")}),
			run.Spawn)
	}
	if run.Report != nil {
		register(server, "studio_report", "交回報給協調者。整件事只交一次；交了窗口就會結束。欄位超過限制會被退回，不會截斷。",
			objectSchema([]string{"conclusion", "summary", "needs_decision"},
				property{"conclusion", stringSchema("結論，一行 1 到 60 字。")},
				property{"summary", stringSchema("摘要，1 到 300 字。")},
				property{"blocker", stringSchema("卡在哪，0 到 100 字；沒有就留空。")},
				property{"needs_decision", &jsonschema.Schema{Type: "boolean", Description: "true 表示協調者必須先問過擁有者才能往下做。"}},
				property{"evidence", textListSchema("證據，最多 5 個，每個 200 字內（檔案路徑、數字）。")}),
			run.Report)
	}
	return server.server
}

// studioWorkerServer offers the tools of StudioWorkerTools and no other.
func studioWorkerServer(version string, run StudioWorkerRun) *sdkmcp.Server {
	server := &toolServer{server: sdkmcp.NewServer(&sdkmcp.Implementation{Name: ServerName, Version: version}, nil), allow: allowOnly(StudioWorkerTools()), markFailures: true}
	if run.Event != nil {
		register(server, "studio_event", "把進度推給窗口。做完或卡住時一定要呼叫。",
			objectSchema([]string{"kind", "summary"},
				property{"kind", stringSchema("progress、blocked 或 done。")},
				property{"summary", stringSchema("摘要，1 到 200 字。")}),
			run.Event)
	}
	return server.server
}
