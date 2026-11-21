// Package mcp serves the MCP tools of the brain over Streamable HTTP.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"telebrain/environment"

	"github.com/google/jsonschema-go/jsonschema"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewHandler returns the Streamable HTTP handler of the todo tools. Every request is answered on its own,
// so a client keeps working across a restart of the process.
func NewHandler(todos *TodoTools, messages *MessageTools, memories *MemoryTools) http.Handler {
	server := sdkmcp.NewServer(&sdkmcp.Implementation{Name: ServerName, Version: environment.Version()}, nil)
	registerTodoTools(server, todos)
	registerMessageTools(server, messages)
	registerMemoryTools(server, memories)
	return sdkmcp.NewStreamableHTTPHandler(
		func(*http.Request) *sdkmcp.Server { return server },
		&sdkmcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true},
	)
}

// ServerName is the name sessions know the MCP server by.
const ServerName = "telebrain"

// ToolNames are the tools the server provides.
func ToolNames() []string {
	return []string{
		"send_message", "mytodo_add", "mytodo_list", "mytodo_update", "mytodo_type_list",
		"mytodo_start", "mytodo_complete", "mytodo_cancel",
		"memory_add", "memory_list", "memory_update", "memory_remove",
	}
}

// PermissionTitles are the titles agent CLIs show when they ask to call a tool of the server.
func PermissionTitles(tool string) []string {
	return []string{
		"mcp__" + ServerName + "__" + tool,
		ServerName + "-" + tool + ": " + tool,
		ServerName + "-" + tool,
		"Running: @" + ServerName + "/" + tool,
		"@" + ServerName + "/" + tool,
		tool,
	}
}

func registerMemoryTools(server *sdkmcp.Server, tools *MemoryTools) {
	chatID := property{"chat_id", stringSchema("呼叫當下的 chat_id；原樣帶入使用者訊息前綴裡的 chat_id。")}
	threadID := property{"thread_id", stringSchema("呼叫當下的 topic；一般對話省略或傳 null。")}
	memoryID := property{"memory_id", integerSchema("記憶編號。")}
	register(server, "memory_add",
		"新增一筆長期記憶（偏好、約束、約定），綁定呼叫當下的 chat/thread。不要用來記錄普通聊天內容；要改內容用 memory_update，要刪除用 memory_remove。全域記憶只能由使用者用 /remember add --global 寫入。",
		objectSchema([]string{"content", "chat_id"}, property{"content", stringSchema("要長期記住的偏好、約束或約定（不是聊天逐則紀錄）。")}, chatID, threadID),
		tools.Add)
	register(server, "memory_list", "列出可見的長期記憶（全域 + 呼叫當下 chat/thread）。",
		objectSchema([]string{"chat_id"}, chatID, threadID), tools.List)
	register(server, "memory_update",
		"更新一筆長期記憶的內容；只能改呼叫當下 chat/thread 自己的列，不能改全域或其他 thread，也不改 scope。",
		objectSchema([]string{"memory_id", "content", "chat_id"}, memoryID, property{"content", stringSchema("覆寫後的內容；不改 scope。")}, chatID, threadID),
		tools.Update)
	register(server, "memory_remove",
		"刪除一筆長期記憶；只能刪呼叫當下 chat/thread 自己的列，不能刪全域或其他 thread。",
		objectSchema([]string{"memory_id", "chat_id"}, memoryID, chatID, threadID), tools.Remove)
}

func registerMessageTools(server *sdkmcp.Server, tools *MessageTools) {
	register(server, "send_message",
		"送出一則 Telegram 回覆。被動串流文字不會當成回覆；要回使用者就呼叫這個。format 可選 plain／html／richMessage；需要粗斜體／標題／表格／<details> 等用 richMessage + Telegram Rich Markdown。整段 text 不要再包一層 ```；內容裡的程式碼區塊可以。",
		objectSchema([]string{"chat_id", "text"},
			property{"chat_id", stringSchema("目標 chat；原樣帶入使用者訊息前綴裡的 chat_id。")},
			property{"text", stringSchema("回覆內容。")},
			property{"thread_id", stringSchema("目標 topic；一般對話省略或傳 null。")},
			property{"format", stringSchema("'plain'、'html' 或 'richMessage'（'markdown' 為別名）；省略時自動偵測 Markdown，每次獨立判斷。需要粗斜體／標題／表格等格式時用 format=richMessage + Telegram Rich Markdown。整段 text 不要再包一層 ```；內容裡的程式碼區塊可以。")},
		),
		tools.Send)
}

func registerTodoTools(server *sdkmcp.Server, tools *TodoTools) {
	idSchema := objectSchema([]string{"todo_id"}, property{"todo_id", integerSchema("mytodo_list 裡看到的編號。")})
	const whenFormat = "格式 'YYYY-MM-DD' 或 'YYYY-MM-DD HH:MM'。"

	register(server, "mytodo_type_list",
		"列出待辦類型。每種類型含給大腦的說明、連接器名稱與參數定義；name 為 null 的那筆是沒有類型的待辦，描述預設連接器。",
		objectSchema(nil),
		func(ctx context.Context, _ struct{}) string { return tools.TypeList(ctx) })
	register(server, "mytodo_add",
		"新增一件待辦。只是記下來，不會自動提醒。要在特定時間收到通知或觸發工作，另外用 schedule_add。新增有類型的待辦前先呼叫 mytodo_type_list，依類型說明詢問使用者或填 params；必填參數沒有預設且推不出來時要先問使用者。",
		objectSchema([]string{"title"},
			property{"title", stringSchema("標題，必填，最多 200 字。")},
			property{"content", stringSchema("內文。可省略。")},
			property{"type", stringSchema("待辦類型名稱，須與已設定的類型一致。")},
			property{"start_at", stringSchema("計畫開始，" + whenFormat)},
			property{"due_at", stringSchema("期限，" + whenFormat + "可省略。")},
			property{"chat_id", stringSchema("訊息前綴裡的 chat_id。有帶時來源記為 chat。")},
			property{"thread_id", stringSchema("訊息前綴裡的 thread。沒有 topic 就省略或傳 null。")},
			property{"advice_id", integerSchema("收件匣建議編號。存在時來源記為 inbox_advice。")},
			property{"params", paramsSchema("額外參數。鍵是連接器參數名稱，值是字串。省略表示不帶。")},
		),
		tools.Add)
	register(server, "mytodo_list", "列出待辦。",
		objectSchema(nil, property{"status", stringSchema("'active'（預設，含 open 與 doing）、'open'、'doing'、'done'、'cancelled'，或 'all' 列全部。")}),
		tools.List)
	register(server, "mytodo_update",
		"修改待辦的標題、內文、類型、開始時間或期限。省略的欄位不改；空字串清除內文、類型、開始或期限。",
		objectSchema([]string{"todo_id"},
			property{"todo_id", integerSchema("mytodo_list 裡看到的編號。")},
			property{"title", stringSchema("新標題。空白會被拒絕。省略表示不改。")},
			property{"content", stringSchema("內文。空字串清除。省略表示不改。")},
			property{"type", stringSchema("類型名稱。空字串清除。省略表示不改。")},
			property{"start_at", stringSchema("計畫開始。空字串清除。省略表示不改。")},
			property{"due_at", stringSchema("期限。空字串清除。省略表示不改。")},
			property{"params", paramsSchema("要合併的額外參數。空字串刪除該鍵。省略表示不改。")},
		),
		tools.Update)
	register(server, "mytodo_start", "把待辦標記成進行中。", idSchema, tools.Start)
	register(server, "mytodo_complete", "把待辦標記成完成。", idSchema, tools.Complete)
	register(server, "mytodo_cancel", "取消待辦（不做了，跟完成不一樣）。", idSchema, tools.Cancel)
}

// register adds a tool whose arguments decode into Arguments and whose answer is plain text.
func register[Arguments any](
	server *sdkmcp.Server,
	name, description string,
	schema *jsonschema.Schema,
	run func(context.Context, Arguments) string,
) {
	server.AddTool(
		&sdkmcp.Tool{Name: name, Description: description, InputSchema: schema},
		func(ctx context.Context, request *sdkmcp.CallToolRequest) (*sdkmcp.CallToolResult, error) {
			var arguments Arguments
			if raw := request.Params.Arguments; len(raw) > 0 {
				if err := json.Unmarshal(raw, &arguments); err != nil {
					return textResult(fmt.Sprintf("錯誤：參數格式不正確：%v", err), true), nil
				}
			}
			return textResult(run(ctx, arguments), false), nil
		},
	)
}

func textResult(text string, isError bool) *sdkmcp.CallToolResult {
	return &sdkmcp.CallToolResult{Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: text}}, IsError: isError}
}

type property struct {
	name   string
	schema *jsonschema.Schema
}

func objectSchema(required []string, properties ...property) *jsonschema.Schema {
	schema := &jsonschema.Schema{Type: "object", Required: required, Properties: map[string]*jsonschema.Schema{}}
	for _, item := range properties {
		schema.Properties[item.name] = item.schema
	}
	return schema
}

func stringSchema(description string) *jsonschema.Schema {
	return &jsonschema.Schema{Type: "string", Description: description}
}

func integerSchema(description string) *jsonschema.Schema {
	return &jsonschema.Schema{Type: "integer", Description: description}
}

func paramsSchema(description string) *jsonschema.Schema {
	return &jsonschema.Schema{Type: "object", Description: description, AdditionalProperties: &jsonschema.Schema{Type: "string"}}
}
