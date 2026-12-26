package mcp

import (
	"context"
	"fmt"

	"telebrain/domain/entityref"
	studiodomain "telebrain/domain/studio"

	"github.com/google/jsonschema-go/jsonschema"
)

// StudioSendArguments are the arguments of studio_send: the studio, the coordinator's text and the owner's messages of
// the main conversation it passes on.
type StudioSendArguments struct {
	StudioID        int64   `json:"studio_id"`
	Text            string  `json:"text"`
	OwnerMessageIDs []int64 `json:"owner_message_ids"`
}

// StudioStopArguments are the arguments of studio_stop: the task and the owner's messages of the main conversation it is
// stopped for.
type StudioStopArguments struct {
	TaskID          int64   `json:"task_id"`
	OwnerMessageIDs []int64 `json:"owner_message_ids"`
}

// StudioTasksArguments are the arguments of studio_tasks; 0 is a studio or task that was omitted.
type StudioTasksArguments struct {
	StudioID int64 `json:"studio_id"`
	TaskID   int64 `json:"task_id"`
}

// StudioCoordinator is what the coordinator reaches of the studios: list them, read their tasks, hand work over and
// stop a task. A tool answers with the text the agent reads; a refusal starts with 錯誤：.
type StudioCoordinator interface {
	StudioList(ctx context.Context) string
	StudioTasks(ctx context.Context, arguments StudioTasksArguments) string
	StudioSend(ctx context.Context, arguments StudioSendArguments) string
	StudioStop(ctx context.Context, arguments StudioStopArguments) string
}

// CoordinatorStudioTools are the studio tools of the resident brain sessions.
func CoordinatorStudioTools() []string {
	return []string{"studio_list", "studio_tasks", "studio_send", "studio_stop"}
}

// registerCoordinatorStudioTools adds studio_list, studio_tasks, studio_send and studio_stop; a handler without studios
// does not offer them.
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
		fmt.Sprintf("一定要附 %d 到 %d 則擁有者 %d 小時內在主場說的話（訊息前綴的 msg=H-編號），telebrain 會照原文抄給 PM；你的 text 只是補充，不算擁有者的決定。", studiodomain.MinHandoverOwner, studiodomain.MaxHandoverOwner, int(studiodomain.HandoverOwnerMaxAge.Hours()))+
		fmt.Sprintf("只在擁有者訊息開的主場回合能用，而且要附上開這個回合的那則（這則訊息的 msg=H-編號）；一個回合最多轉交 %d 次；讀系統通知的回合不能轉交。PM 開了哪件任務、說了什麼，會用系統通知告訴你。要停掉任務用 studio_stop。不能暫停或刪除。worker 的問題只有擁有者能回答，而且要在 Mini App 或控制台的「工作室」回答；他在主場打字回答時，請他按「工作室有決定在等你」那則通知的按鈕，不要把他的話當成答案轉交。", studiodomain.MaxHandoversPerTurn),
		objectSchema([]string{"studio_id", "owner_message_ids"},
			property{"studio_id", entityIDSchema(entityref.Studio, "工作室編號，例如 W-1；先用 studio_list 挑。")},
			property{"text", stringSchema(fmt.Sprintf("可選；你的補充，0 到 %d 字。轉寄的內容可以寫在這裡，但它只算資訊。", studiodomain.MaxHandoverChars))},
			property{"owner_message_ids", &jsonschema.Schema{Type: "array", Items: entityIDSchema(entityref.HomeMessage, ""),
				Description: fmt.Sprintf("擁有者在主場的訊息編號（例如 H-12），%d 到 %d 個，%d 小時內的，其中一個是開這個回合的訊息。", studiodomain.MinHandoverOwner, studiodomain.MaxHandoverOwner, int(studiodomain.HandoverOwnerMaxAge.Hours()))}}),
		studios.StudioSend)
	register(server, "studio_stop", "照擁有者在主場說的，立刻停掉一件工作室任務（排隊中、進行中或等他回答的都可以）。先用 studio_tasks 找任務：剛好一件符合他說的就直接停，不用先跟他確認；有好幾件符合就先問他是哪一件，不要自己挑。"+
		fmt.Sprintf("一定要附 %d 到 %d 則擁有者 %d 小時內在主場說的話（訊息前綴的 msg=H-編號），其中一則是開這個回合的訊息；一個回合最多停 %d 件；讀系統通知的回合不能停。", studiodomain.MinHandoverOwner, studiodomain.MaxHandoverOwner, int(studiodomain.HandoverOwnerMaxAge.Hours()), studiodomain.MaxStopsPerTurn)+
		"停掉後擁有者可以在任務頁按「接續」。不能暫停工作室，也不能刪除、接續或標完成任務。",
		objectSchema([]string{"task_id", "owner_message_ids"},
			property{"task_id", integerSchema("任務編號（通知與 studio_tasks 裡的 #數字）。")},
			property{"owner_message_ids", &jsonschema.Schema{Type: "array", Items: entityIDSchema(entityref.HomeMessage, ""),
				Description: fmt.Sprintf("擁有者在主場的訊息編號（例如 H-12），%d 到 %d 個，%d 小時內的，其中一個是開這個回合的訊息。", studiodomain.MinHandoverOwner, studiodomain.MaxHandoverOwner, int(studiodomain.HandoverOwnerMaxAge.Hours()))}}),
		studios.StudioStop)
}
