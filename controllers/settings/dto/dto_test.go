package dto

import (
	"encoding/json"
	"testing"
)

const baseConfigJSON = `"chat":{"token":"t","allowed":{},"group_id":0,"admin_id":0},"mcp":{"token":"t"},"brain":{},"providers":[],"agents":{}`

// Feature: 儲存設定請求
//
//	Scenario: 記錄選填欄位是否出現、忽略唯讀的 defaults（go-runtime-skeleton: Settings save validation parity）
//	  Given 帶或不帶 heartbeat、inbox.advice_enabled、features.todo_sync 與 defaults 的請求本文
//	  When 解碼成 SaveConfigRequest
//	  Then HasHeartbeat、HasAdviceEnabled、HasTodoSync 與 HasDisplayName 反映欄位是否存在；defaults 不造成未知欄位錯誤
func Test_SaveConfigRequest_UnmarshalJSON_RecordsPresence_Table(t *testing.T) {
	tests := []struct {
		name                 string
		body                 string
		wantHeartbeat        bool
		wantAdviceEnabled    bool
		wantHeartbeatMinutes uint64
		wantTodoSync         bool
		wantDisplayName      bool
		wantShowTab          bool
		wantMiniApp          bool
		wantMCPGateway       bool
		wantAdviceAutoAsk    bool
		wantHabitLearning    bool
		wantCoworkerBot      bool
		wantAnalysisAgent    bool
	}{
		{name: "neither field", body: `{` + baseConfigJSON + `}`, wantHeartbeatMinutes: 30},
		{name: "heartbeat only", body: `{` + baseConfigJSON + `,"heartbeat":{"interval_minutes":5}}`, wantHeartbeat: true, wantHeartbeatMinutes: 5},
		{name: "retired preview check", body: `{` + baseConfigJSON + `,"heartbeat":{"interval_minutes":5,"check_preview":true}}`, wantHeartbeat: true, wantHeartbeatMinutes: 5},
		{name: "advice only", body: `{` + baseConfigJSON + `,"inbox":{"advice_enabled":true}}`, wantAdviceEnabled: true, wantHeartbeatMinutes: 30},
		{name: "inbox without advice", body: `{` + baseConfigJSON + `,"inbox":{"raw_retention_days":3}}`, wantHeartbeatMinutes: 30},
		{name: "analysis agent only", body: `{` + baseConfigJSON + `,"inbox":{"analysis_agent":""}}`, wantAnalysisAgent: true, wantHeartbeatMinutes: 30},
		{name: "show tab only", body: `{` + baseConfigJSON + `,"inbox":{"show_tab":false}}`, wantShowTab: true, wantHeartbeatMinutes: 30},
		{name: "todo sync only", body: `{` + baseConfigJSON + `,"features":{"todo_sync":false}}`, wantTodoSync: true, wantHeartbeatMinutes: 30},
		{name: "retired advice send field", body: `{` + baseConfigJSON + `,"features":{"advice_send":true}}`, wantHeartbeatMinutes: 30},
		{name: "advice auto ask only", body: `{` + baseConfigJSON + `,"features":{"advice_auto_ask":true}}`, wantAdviceAutoAsk: true, wantHeartbeatMinutes: 30},
		{name: "habit learning only", body: `{` + baseConfigJSON + `,"features":{"habit_learning":true}}`, wantHabitLearning: true, wantHeartbeatMinutes: 30},
		{name: "coworker bot only", body: `{` + baseConfigJSON + `,"features":{"coworker_bot":true}}`, wantCoworkerBot: true, wantHeartbeatMinutes: 30},
		{name: "features without todo sync", body: `{` + baseConfigJSON + `,"features":{}}`, wantHeartbeatMinutes: 30},
		{name: "display name only", body: `{"chat":{"token":"t","allowed":{},"group_id":0,"admin_id":0},"mcp":{"token":"t"},"brain":{"display_name":""},"providers":[],"agents":{}}`, wantDisplayName: true, wantHeartbeatMinutes: 30},
		{name: "gateway block", body: `{` + baseConfigJSON + `,"mcp_gateway":{"enabled":false}}`, wantMCPGateway: true, wantHeartbeatMinutes: 30},
		{name: "miniapp block", body: `{` + baseConfigJSON + `,"miniapp":{"enabled":false}}`, wantMiniApp: true, wantHeartbeatMinutes: 30},
		{name: "defaults key is ignored", body: `{` + baseConfigJSON + `,"defaults":{"brain_briefing":"x"}}`, wantHeartbeatMinutes: 30},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var request SaveConfigRequest

			if err := json.Unmarshal([]byte(testCase.body), &request); err != nil {
				t.Fatalf("Unmarshal: %v", err)
			}

			if request.HasHeartbeat != testCase.wantHeartbeat || request.HasAdviceEnabled != testCase.wantAdviceEnabled || request.HasTodoSync != testCase.wantTodoSync || request.HasDisplayName != testCase.wantDisplayName || request.HasShowTab != testCase.wantShowTab || request.HasMiniApp != testCase.wantMiniApp || request.HasMCPGateway != testCase.wantMCPGateway || request.HasAdviceAutoAsk != testCase.wantAdviceAutoAsk || request.HasHabitLearning != testCase.wantHabitLearning || request.HasCoworkerBot != testCase.wantCoworkerBot || request.HasAnalysisAgent != testCase.wantAnalysisAgent || request.Config.Heartbeat.IntervalMinutes != testCase.wantHeartbeatMinutes {
				t.Fatalf("request = %+v", request)
			}
		})
	}
}

// Feature: 儲存設定請求
//
//	Scenario: 不合法的本文回傳錯誤
//	  Given 不是 JSON 物件或缺必填欄位的本文
//	  When 解碼成 SaveConfigRequest
//	  Then 回傳錯誤
func Test_SaveConfigRequest_UnmarshalJSON_ReturnsError_Table(t *testing.T) {
	for _, body := range []string{`[]`, `{`, `{}`} {
		var request SaveConfigRequest
		if err := json.Unmarshal([]byte(body), &request); err == nil {
			t.Errorf("body %q was accepted: %+v", body, request)
		}
	}
}
