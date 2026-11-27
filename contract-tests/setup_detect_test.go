package contracttests

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

// detectToken is shaped like a bot token; the fake Bot API accepts any token.
const detectToken = "123456789:AAContractDetectToken_abcdef"

// encodePoll is the JSON of the parameters of one getUpdates call; keys are sorted.
func encodePoll(t *testing.T, poll map[string]any) string {
	t.Helper()
	content, err := json.Marshal(poll)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// Feature: 首次設定的聊天偵測
//
//	Scenario: 設定模式回傳看過的聊天且不確認更新（settings-web-ui: Setup chat detection endpoint）
//	  Given 設定模式的實例，bot 收過一則私訊與一則群組訊息
//	  When 偵測兩次
//	  Then 兩次都回 bot username 與兩個聊天（新到舊、台灣時間），getUpdates 沒有 offset，回應與輸出不含 token
func Test_SetupDetect_SetupMode_ReturnsChatsWithoutAcknowledging(t *testing.T) {
	verifies(t, "settings-web-ui", "Setup chat detection endpoint")
	ctx, inst := startWith(t, harness.Options{SetupOnly: true})
	inst.Bot.SendText(10000001, 10000001, "hi")
	inst.Bot.SendText(-100200300, 10000001, "hello group")

	detect := func() map[string]any {
		return inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/settings/api/setup/detect", map[string]any{"token": detectToken}).DecodeObject(t)
	}
	first := detect()
	second := detect()

	for _, body := range []map[string]any{first, second} {
		bot := readObject(t, body, "bot")
		chats := readList(t, body, "chats")
		if body["ok"] != true || bot["username"] != harness.BotUsername || len(chats) != 2 {
			t.Fatalf("detection = %v", body)
		}
		group, _ := chats[0].(map[string]any)
		private, _ := chats[1].(map[string]any)
		if group["chat_id"] != float64(-100200300) || group["kind"] != "supergroup" || group["title"] != "Group" || group["from_id"] != float64(10000001) {
			t.Fatalf("group = %v", group)
		}
		if private["chat_id"] != float64(10000001) || private["kind"] != "private" || private["title"] != "User" || private["from_name"] != "User10000001" {
			t.Fatalf("private = %v", private)
		}
		lastAt, _ := private["last_at"].(string)
		if at, err := time.Parse(time.RFC3339, lastAt); err != nil || !strings.HasSuffix(lastAt, "+08:00") || time.Since(at) > time.Minute {
			t.Fatalf("last_at = %q (%v)", lastAt, err)
		}
	}
	polls := inst.Bot.ListPolls()
	if len(polls) != 2 {
		t.Fatalf("polls = %v", polls)
	}
	for _, poll := range polls {
		if got := encodePoll(t, poll); got != `{"allowed_updates":["message"],"limit":100,"timeout":0}` {
			t.Fatalf("detection poll = %s", got)
		}
	}
	if strings.Contains(inst.ReadOutput(), detectToken) {
		t.Fatal("the output contains the token")
	}
}

// Feature: 首次設定的聊天偵測
//
//	Scenario: 執行中拒絕偵測，polling 要求 message 與 callback_query（settings-web-ui: Detection refused while running）
//	  Given 執行中的實例
//	  When 偵測
//	  Then 409，沒有多呼叫 getMe；runtime 的每次 getUpdates 都要求 message 與 callback_query
func Test_SetupDetect_Running_IsRefused(t *testing.T) {
	verifies(t, "settings-web-ui", "Setup chat detection endpoint")
	ctx, inst := startWith(t, harness.Options{})
	harness.Eventually(t, 10*time.Second, "a runtime poll", func() bool { return inst.Bot.CountPolls() > 0 })
	identityChecks := len(inst.Bot.ListRequestsNamed("getMe"))

	body := inst.Console.Expect(ctx, t, http.StatusConflict, http.MethodPost, "/settings/api/setup/detect", map[string]any{"token": detectToken}).DecodeObject(t)

	if message, _ := body["error"].(string); body["ok"] != false || message != "bot 正在執行，偵測只在首次設定時可用" {
		t.Fatalf("refusal = %v", body)
	}
	if got := len(inst.Bot.ListRequestsNamed("getMe")); got != identityChecks {
		t.Fatalf("getMe calls went from %d to %d", identityChecks, got)
	}
	for _, poll := range inst.Bot.ListPolls() {
		allowed, err := json.Marshal(poll["allowed_updates"])
		if err != nil || string(allowed) != `["message","callback_query"]` {
			t.Fatalf("runtime poll = %v", poll)
		}
	}
}
