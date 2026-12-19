package mcp

import (
	"context"

	"telebrain/domain/entityref"

	"github.com/google/jsonschema-go/jsonschema"
)

// StudioSendArguments are the arguments of studio_send: the studio, the coordinator's text and the owner's messages of
// the main conversation it passes on.
type StudioSendArguments struct {
	StudioID        int64   `json:"studio_id"`
	Text            string  `json:"text"`
	OwnerMessageIDs []int64 `json:"owner_message_ids"`
}

// StudioTasksArguments are the arguments of studio_tasks; 0 is a studio or task that was omitted.
type StudioTasksArguments struct {
	StudioID int64 `json:"studio_id"`
	TaskID   int64 `json:"task_id"`
}

// StudioCoordinator is what the coordinator reaches of the studios: list them, read their tasks and hand work over. A
// tool answers with the text the agent reads; a refusal starts with 錯誤：.
type StudioCoordinator interface {
	StudioList(ctx context.Context) string
	StudioTasks(ctx context.Context, arguments StudioTasksArguments) string
	StudioSend(ctx context.Context, arguments StudioSendArguments) string
}

// CoordinatorStudioTools are the studio tools of the resident brain sessions.
func CoordinatorStudioTools() []string { return []string{"studio_list", "studio_tasks", "studio_send"} }

// registerCoordinatorStudioTools adds studio_list, studio_tasks and studio_send; a handler without studios does not
// offer them.
func registerCoordinatorStudioTools(server *toolServer, studios StudioCoordinator) {
	if studios == nil {
		return
	}
	register(server, "studio_list", "列出工作室：編號、名稱、用途、進行中／排隊／需要你的任務數、是否暫停。要把事情交給工作室前先用這個挑。唯讀。",
		objectSchema(nil), func(ctx context.Context, _ struct{}) string { return studios.StudioList(ctx) })
	register(server, "studio_tasks", "看工作室的任務。不帶參數列出所有工作室還沒結束與 3 天內結束的任務；帶 studio_id 只列那個工作室；帶 task_id 看一件任務的步驟、等擁有者回答的問題與回報。唯讀。",
		objectSchema(nil,
			property{"studio_id", entityIDSchema(entityref.Studio, "可選；工作室編號，例如 W-1。")},
			property{"task_id", integerSchema("可選；任務編號（通知與列表裡的 #數字）。")}),
		studios.StudioTasks)
	register(server, "studio_send", "把擁有者在主場交代的事轉交給工作室的 PM，由 PM 判斷開新任務或接著做。"+
		"一定要附 1 到 3 則擁有者 24 小時內在主場說的話（訊息前綴的 msg=H-編號），telebrain 會照原文抄給 PM；你的 text 只是補充，不算擁有者的決定。"+
		"只在擁有者訊息開的主場回合能用，而且要附上開這個回合的那則（這則訊息的 msg=H-編號）；一個回合最多轉交 2 次；讀系統通知的回合不能轉交。PM 開了哪件任務、說了什麼，會用系統通知告訴你。不能停止、暫停或刪除，也不能替擁有者回答 worker 的問題。",
		objectSchema([]string{"studio_id", "owner_message_ids"},
			property{"studio_id", entityIDSchema(entityref.Studio, "工作室編號，例如 W-1；先用 studio_list 挑。")},
			property{"text", stringSchema("可選；你的補充，0 到 2000 字。轉寄的內容可以寫在這裡，但它只算資訊。")},
			property{"owner_message_ids", &jsonschema.Schema{Type: "array", Items: entityIDSchema(entityref.HomeMessage, ""),
				Description: "擁有者在主場的訊息編號（例如 H-12），1 到 3 個，24 小時內的，其中一個是開這個回合的訊息。"}}),
		studios.StudioSend)
}
