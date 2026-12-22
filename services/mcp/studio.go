package mcp

import (
	"context"
	"slices"

	"github.com/google/jsonschema-go/jsonschema"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// StudioSayArguments are the arguments of studio_say.
type StudioSayArguments struct {
	Body    string  `json:"body"`
	TaskIDs []int64 `json:"task_ids"`
}

// StudioTaskNewArguments are the arguments of studio_task_new; a nil title, model or effort was omitted.
type StudioTaskNewArguments struct {
	Task   string  `json:"task"`
	Title  *string `json:"title"`
	Model  *string `json:"model"`
	Effort *string `json:"effort"`
}

// StudioTaskSendArguments are the arguments of studio_task_send.
type StudioTaskSendArguments struct {
	TaskID          int64   `json:"task_id"`
	Message         string  `json:"message"`
	OwnerMessageIDs []int64 `json:"owner_message_ids"`
}

// StudioAskPMArguments are the arguments of studio_ask_pm.
type StudioAskPMArguments struct {
	Question string `json:"question"`
}

// StudioReportArguments are the arguments of studio_report.
type StudioReportArguments struct {
	TaskID        int64    `json:"task_id"`
	Conclusion    string   `json:"conclusion"`
	Summary       string   `json:"summary"`
	Blocker       string   `json:"blocker"`
	NeedsDecision bool     `json:"needs_decision"`
	Evidence      []string `json:"evidence"`
}

// StudioStep is one step of studio_steps.
type StudioStep struct {
	Text string `json:"text"`
	Mark string `json:"mark"`
}

// StudioStepsArguments are the arguments of studio_steps.
type StudioStepsArguments struct {
	Steps []StudioStep `json:"steps"`
}

// StudioOption is one option of studio_ask.
type StudioOption struct {
	Label       string `json:"label"`
	Description string `json:"desc"`
}

// StudioAskArguments are the arguments of studio_ask.
type StudioAskArguments struct {
	Question string         `json:"question"`
	Options  []StudioOption `json:"options"`
}

// StudioSpawnArguments are the arguments of studio_spawn; a nil model or effort was omitted.
type StudioSpawnArguments struct {
	Task   string  `json:"task"`
	Model  *string `json:"model"`
	Effort *string `json:"effort"`
}

// StudioEventArguments are the arguments of studio_event.
type StudioEventArguments struct {
	Kind    string `json:"kind"`
	Summary string `json:"summary"`
}

// StudioPMRun is what the token of a studio PM reaches: its four tools, bound to that PM session. A tool answers with
// the text the agent reads; a refusal starts with 錯誤：.
type StudioPMRun struct {
	Say      func(ctx context.Context, arguments StudioSayArguments) string
	TaskNew  func(ctx context.Context, arguments StudioTaskNewArguments) string
	TaskSend func(ctx context.Context, arguments StudioTaskSendArguments) string
	Report   func(ctx context.Context, arguments StudioReportArguments) string
}

// StudioWorkerRun is what the token of a studio worker reaches: its four tools, bound to that worker session.
type StudioWorkerRun struct {
	Steps func(ctx context.Context, arguments StudioStepsArguments) string
	Event func(ctx context.Context, arguments StudioEventArguments) string
	AskPM func(ctx context.Context, arguments StudioAskPMArguments) string
	Ask   func(ctx context.Context, arguments StudioAskArguments) string
	Spawn func(ctx context.Context, arguments StudioSpawnArguments) string
}

// StudioSubWorkerRun is what the token of a studio sub-worker reaches: studio_event, bound to that session.
type StudioSubWorkerRun struct {
	Event func(ctx context.Context, arguments StudioEventArguments) string
}

// BeginStudioPM issues the token of a studio PM; end revokes it and may be called more than once.
func (registry *RunRegistry) BeginStudioPM(run StudioPMRun) (token string, end func()) {
	return registry.begin(Run{StudioPM: &run})
}

// BeginStudioWorker issues the token of a studio worker; end revokes it and may be called more than once.
func (registry *RunRegistry) BeginStudioWorker(run StudioWorkerRun) (token string, end func()) {
	return registry.begin(Run{StudioWorker: &run})
}

// BeginStudioSubWorker issues the token of a studio sub-worker; end revokes it and may be called more than once.
func (registry *RunRegistry) BeginStudioSubWorker(run StudioSubWorkerRun) (token string, end func()) {
	return registry.begin(Run{StudioSubWorker: &run})
}

// StudioPMTools are every tool a studio PM is offered.
func StudioPMTools() []string {
	return []string{"studio_say", "studio_task_new", "studio_task_send", "studio_report"}
}

// StudioWorkerTools are every tool a studio worker is offered.
func StudioWorkerTools() []string {
	return []string{"studio_steps", "studio_event", "studio_ask_pm", "studio_ask", "studio_spawn"}
}

// StudioSubWorkerTools are every tool a studio sub-worker is offered.
func StudioSubWorkerTools() []string { return []string{"studio_event"} }

// StudioReservedTools are the telebrain tools a session that is offered role may not call: every other tool of the
// server, the tools of the other studio roles included.
func StudioReservedTools(role []string) []string {
	var reserved []string
	for _, name := range slices.Concat(ToolNames(), StudioPMTools(), StudioWorkerTools(), StudioSubWorkerTools()) {
		if !slices.Contains(role, name) && !slices.Contains(reserved, name) {
			reserved = append(reserved, name)
		}
	}
	return reserved
}

func studioServer(version string, tools []string) *toolServer {
	return &toolServer{server: sdkmcp.NewServer(&sdkmcp.Implementation{Name: ServerName, Version: version}, nil), allow: allowOnly(tools), markFailures: true}
}

func modelProperties() []property {
	return []property{
		{"model", stringSchema("可選；模型，必須是已啟用的 claude-code 模型。省略用 AI Provider 的預設。")},
		{"effort", stringSchema("可選；強度。省略用 AI Provider 的預設。")},
	}
}

// studioPMServer offers the tools of StudioPMTools and no other.
func studioPMServer(version string, run StudioPMRun) *sdkmcp.Server {
	server := studioServer(version, StudioPMTools())
	if run.Say != nil {
		register(server, "studio_say", "在工作室對話裡對擁有者說話。你回合裡的其他文字擁有者看不到，只有這個工具會出現在對話。",
			objectSchema([]string{"body"},
				property{"body", stringSchema("要說的話，1 到 4000 字，可用粗體、清單、程式碼、連結與引言。")},
				property{"task_ids", &jsonschema.Schema{Type: "array", Items: &jsonschema.Schema{Type: "integer"},
					Description: "這則訊息講到的任務編號，最多 5 個，只能是這個工作室的任務；講到某件任務時一定要帶，畫面會在訊息上方標出這些任務。"}}),
			run.Say)
	}
	if run.TaskNew != nil {
		register(server, "studio_task_new", "開一件任務。有空位就立刻開 worker 去做，沒有就排隊；worker 的事件會主動推給你。",
			objectSchema([]string{"task"}, slices.Concat([]property{
				{"task", stringSchema("交給 worker 的任務，1 到 2000 字；要自成一體，worker 看不到這段對話。")},
				{"title", stringSchema("可選；任務標題，1 到 60 字。省略就取任務第一行。")},
			}, modelProperties())...),
			run.TaskNew)
	}
	if run.TaskSend != nil {
		register(server, "studio_task_send", "把話轉給進行中或需要你的任務的 worker。你的話只是資訊，不算擁有者的決定；"+
			"要轉擁有者的決定時用 owner_message_ids 附上他的原話，附上他在問題之後說的話才算回答需要你的任務。",
			objectSchema([]string{"task_id", "message"},
				property{"task_id", integerSchema("任務編號。")},
				property{"message", stringSchema("你要說的話，1 到 2000 字。")},
				property{"owner_message_ids", &jsonschema.Schema{Type: "array", Items: &jsonschema.Schema{Type: "integer"},
					Description: "可選；要附上的擁有者訊息編號，最多 3 個，只能是這個工作室對話裡擁有者的訊息。"}}),
			run.TaskSend)
	}
	if run.Report != nil {
		register(server, "studio_report", "替一件 worker 已結束的任務交回報給協調者。每件任務只交一次；欄位超過限制會被退回，不會截斷。",
			objectSchema([]string{"task_id", "conclusion", "summary", "needs_decision"},
				property{"task_id", integerSchema("任務編號。")},
				property{"conclusion", stringSchema("結論，一行 1 到 60 字。")},
				property{"summary", stringSchema("摘要，1 到 300 字。")},
				property{"blocker", stringSchema("卡在哪，0 到 100 字；沒有就留空。")},
				property{"needs_decision", &jsonschema.Schema{Type: "boolean", Description: "true 表示協調者必須先問過擁有者才能往下做。"}},
				property{"evidence", textListSchema("證據，最多 5 個，每個 200 字內（檔案路徑、數字）。")}),
			run.Report)
	}
	return server.server
}

func eventSchema() *jsonschema.Schema {
	return objectSchema([]string{"kind", "summary"},
		property{"kind", stringSchema("progress、blocked 或 done；做完時用 done。")},
		property{"summary", stringSchema("摘要，1 到 200 字。")})
}

// studioWorkerServer offers the tools of StudioWorkerTools and no other.
func studioWorkerServer(version string, run StudioWorkerRun) *sdkmcp.Server {
	server := studioServer(version, StudioWorkerTools())
	if run.Steps != nil {
		register(server, "studio_steps", "列出或更新這件任務的步驟；每次都給完整清單，會取代舊的。",
			objectSchema([]string{"steps"},
				property{"steps", &jsonschema.Schema{Type: "array", Description: "1 到 20 步。", Items: objectSchema([]string{"text", "mark"},
					property{"text", stringSchema("步驟，1 到 80 字。")},
					property{"mark", stringSchema("done、doing 或 todo。")})}}),
			run.Steps)
	}
	if run.Event != nil {
		register(server, "studio_event", "把進度推給 PM。做完或卡住時一定要呼叫。", eventSchema(), run.Event)
	}
	if run.AskPM != nil {
		register(server, "studio_ask_pm", "問 PM 一個查得到的事實（擁有者之前的選擇、筆記、PR 狀態）。PM 不替擁有者做決定；答案會以下一個訊息送來。",
			objectSchema([]string{"question"}, property{"question", stringSchema("問題，1 到 500 字。")}),
			run.AskPM)
	}
	if run.Ask != nil {
		register(server, "studio_ask", "請擁有者從 2 到 4 個選項選一個。問了就結束這個回合，等答案以下一個訊息送來。已有問題沒回答時不能再問。",
			objectSchema([]string{"question", "options"},
				property{"question", stringSchema("問題，1 到 120 字。")},
				property{"options", &jsonschema.Schema{Type: "array", Description: "2 到 4 個選項，第一個是你建議的。", Items: objectSchema([]string{"label"},
					property{"label", stringSchema("選項，1 到 30 字。")},
					property{"desc", stringSchema("可選；說明，0 到 80 字。")})}}),
			run.Ask)
	}
	if run.Spawn != nil {
		register(server, "studio_spawn", "開一個子 worker 幫你做這件任務的一部分；它的事件會主動推給你，你不用輪詢。",
			objectSchema([]string{"task"}, slices.Concat([]property{
				{"task", stringSchema("交給子 worker 的任務，1 到 2000 字；要自成一體，它看不到你的對話。")},
			}, modelProperties())...),
			run.Spawn)
	}
	return server.server
}

// studioSubWorkerServer offers the tools of StudioSubWorkerTools and no other.
func studioSubWorkerServer(version string, run StudioSubWorkerRun) *sdkmcp.Server {
	server := studioServer(version, StudioSubWorkerTools())
	if run.Event != nil {
		register(server, "studio_event", "把進度推給開你的 worker。做完或卡住時一定要呼叫。", eventSchema(), run.Event)
	}
	return server.server
}
