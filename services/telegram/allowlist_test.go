package telegram_test

import (
	"testing"

	settingsdomain "telebrain/domain/settings"
	"telebrain/services/telegram"
)

func int64Pointer(value int64) *int64 { return &value }

func stringPointer(value string) *string { return &value }

// Feature: Telegram 收訊允許名單
//
//	Scenario: 依 chat、使用者與話題決定是否放行（go-telegram-brain: Telegram intake and allowlist parity）
//	  Given chat -100 允許使用者 7，各種話題限制
//	  When 以不同 chat、使用者與 message_thread_id 查詢
//	  Then 名單外的 chat 或使用者被拒；有 thread_ids 時只放行清單內話題，General 需清單含 null
func Test_Allowlist_Admit_Table(t *testing.T) {
	tests := []struct {
		name      string
		access    settingsdomain.ChatAccess
		chatID    int64
		senderID  int64
		threadID  *int64
		wantAdmit bool
	}{
		{name: "allowed chat and user without thread limit", access: settingsdomain.ChatAccess{UserIDs: []int64{7}}, chatID: -100, senderID: 7, wantAdmit: true},
		{name: "unknown chat", access: settingsdomain.ChatAccess{UserIDs: []int64{7}}, chatID: -200, senderID: 7},
		{name: "user outside the chat list", access: settingsdomain.ChatAccess{UserIDs: []int64{7}}, chatID: -100, senderID: 8},
		{name: "any topic when thread_ids omitted", access: settingsdomain.ChatAccess{UserIDs: []int64{7}}, chatID: -100, senderID: 7, threadID: int64Pointer(99), wantAdmit: true},
		{name: "listed topic", access: settingsdomain.ChatAccess{UserIDs: []int64{7}, ThreadIDs: []*int64{int64Pointer(42)}}, chatID: -100, senderID: 7, threadID: int64Pointer(42), wantAdmit: true},
		{name: "topic outside the list", access: settingsdomain.ChatAccess{UserIDs: []int64{7}, ThreadIDs: []*int64{int64Pointer(42)}}, chatID: -100, senderID: 7, threadID: int64Pointer(99)},
		{name: "General without null in the list", access: settingsdomain.ChatAccess{UserIDs: []int64{7}, ThreadIDs: []*int64{int64Pointer(42)}}, chatID: -100, senderID: 7},
		{name: "General thread id 1 without null in the list", access: settingsdomain.ChatAccess{UserIDs: []int64{7}, ThreadIDs: []*int64{int64Pointer(42)}}, chatID: -100, senderID: 7, threadID: int64Pointer(1)},
		{name: "General with null in the list", access: settingsdomain.ChatAccess{UserIDs: []int64{7}, ThreadIDs: []*int64{nil, int64Pointer(42)}}, chatID: -100, senderID: 7, wantAdmit: true},
		{name: "General thread id 1 with null in the list", access: settingsdomain.ChatAccess{UserIDs: []int64{7}, ThreadIDs: []*int64{nil}}, chatID: -100, senderID: 7, threadID: int64Pointer(1), wantAdmit: true},
		{name: "empty thread list means no limit", access: settingsdomain.ChatAccess{UserIDs: []int64{7}, ThreadIDs: []*int64{}}, chatID: -100, senderID: 7, threadID: int64Pointer(5), wantAdmit: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			allowlist := telegram.NewAllowlist(settingsdomain.ChatConfig{Allowed: map[int64]settingsdomain.ChatAccess{-100: testCase.access}})

			got := allowlist.Admit(testCase.chatID, testCase.senderID, telegram.IncomingThreadID(testCase.threadID))

			if got != testCase.wantAdmit {
				t.Fatalf("Admit = %v, want %v", got, testCase.wantAdmit)
			}
		})
	}
}

// Feature: Telegram 話題識別
//
//	Scenario: message_thread_id 轉成內部 thread_id（go-telegram-brain: Telegram intake and allowlist parity）
//	  Given 缺席、1 與其他值的 message_thread_id
//	  When 呼叫 IncomingThreadID
//	  Then 缺席與 1（General）為 nil，其他值為十進位字串
func Test_IncomingThreadID_Table(t *testing.T) {
	tests := []struct {
		name  string
		input *int64
		want  *string
	}{
		{name: "absent", input: nil, want: nil},
		{name: "General", input: int64Pointer(1), want: nil},
		{name: "topic", input: int64Pointer(42), want: stringPointer("42")},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := telegram.IncomingThreadID(testCase.input)

			if (got == nil) != (testCase.want == nil) || (got != nil && *got != *testCase.want) {
				t.Fatalf("IncomingThreadID = %v, want %v", got, testCase.want)
			}
		})
	}
}

// Feature: 同事群組不走信任路由
//
//	Scenario: 同事群組的使用者在信任路由與按鈕上都不被接受
//	  Given 群組 -300 是同事群組、使用者 7 在名單
//	  When 檢查訊息與按鈕
//	  Then 兩者都拒絕
//
// spectra-scenario: coworker-bot / Feature off ignores the group
func Test_Allowlist_CoworkerGroupsAreNotTrusted(t *testing.T) {
	allowlist := telegram.NewAllowlist(settingsdomain.ChatConfig{Allowed: map[int64]settingsdomain.ChatAccess{-300: {UserIDs: []int64{7}, Kind: settingsdomain.ChatCoworker}}})

	if allowlist.Admit(-300, 7, nil) || allowlist.AdmitPresser(-300, 7) {
		t.Fatal("a coworker group is admitted as a trusted chat")
	}
}
