package inbox_test

import (
	"strings"
	"testing"

	"telebrain/domain/inbox"
)

// Feature: 群組再判斷輸出解析
//
//	Scenario: 各種可能的模型輸出形態得到哪個錯誤（go-advice-group-reeval-parse: Group re-evaluation identifies triggers unambiguously）
//	  Given 觸發紀錄是 inbound 1278714 與 outbound 1278715，成員 96
//	  When 解析鍵名換成 id／ID／messageId、數字包成字串、null、帶小數點，或把 outbound 一起指派
//	  Then 鍵名或型別不對一律得到「assignment.message_id 必須是整數」；指派 outbound 得到「未知 inbound id」；漏掉 inbound 與格式錯誤各有自己的錯誤
func Test_ParseGroupReevalOutput_ShapesAndTheirErrors(t *testing.T) {
	const integerError = "assignment.message_id 必須是整數"
	testCases := []struct {
		name    string
		raw     string
		wantErr string
	}{
		{"schema keys", `{"assignments":[{"message_id":1278714,"advice_id":96}],"suggestions":[]}`, ""},
		{"fenced json", "```json\n" + `{"assignments":[{"message_id":1278714,"advice_id":null}]}` + "\n```", ""},
		{"key id", `{"assignments":[{"id":1278714,"advice_id":96}]}`, integerError},
		{"key ID", `{"assignments":[{"ID":1278714,"advice_id":96}]}`, integerError},
		{"key messageId", `{"assignments":[{"messageId":1278714,"advice_id":96}]}`, integerError},
		{"number as string", `{"assignments":[{"message_id":"1278714","advice_id":96}]}`, integerError},
		{"null message_id", `{"assignments":[{"message_id":null,"advice_id":96}]}`, integerError},
		{"fraction notation", `{"assignments":[{"message_id":1278714.0,"advice_id":96}]}`, integerError},
		{"assignment without message_id", `{"assignments":[{"advice_id":96}]}`, integerError},
		{"outbound only", `{"assignments":[{"message_id":1278715,"advice_id":96}]}`, "assignment 含未知 inbound id 1278715"},
		{"inbound and outbound", `{"assignments":[{"message_id":1278714,"advice_id":96},{"message_id":1278715,"advice_id":96}]}`, "assignment 含未知 inbound id 1278715"},
		{"inbound missing", `{"assignments":[],"suggestions":[]}`, "assignments 必須剛好涵蓋每一則觸發 inbound"},
		{"assignments is an object", `{"assignments":{"message_id":1278714,"advice_id":96}}`, "assignments 必須是陣列"},
		{"unknown member", `{"assignments":[{"message_id":1278714,"advice_id":7}]}`, "assignment 指向非成員 advice_id 7"},
		{"string advice_id", `{"assignments":[{"message_id":1278714,"advice_id":"96"}]}`, "assignment.advice_id 必須是整數或 null"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := inbox.ParseGroupReevalOutput(testCase.raw, []int64{96}, []int64{1278714}, levelsOf(inbox.ReevalWithReply, 96))

			switch {
			case testCase.wantErr == "" && err != nil:
				t.Fatalf("error = %v", err)
			case testCase.wantErr != "" && (err == nil || !strings.Contains(err.Error(), testCase.wantErr)):
				t.Fatalf("error = %v, want %q", err, testCase.wantErr)
			}
		})
	}
}
