package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

// Feature: 排程與追蹤事項沒有專案
//
//	Scenario: 建立與修改的工具不接受也不提專案（async-mcp-followup: Brain can create cancel and list followups via MCP；schedule-management: Shared schedule creation validation）
//	  Given 大腦的工具清單
//	  When 讀 schedule_add、schedule_edit、followup_add 的參數與說明
//	  Then 沒有 project 參數，也沒有提到 project
func Test_Handler_ScheduleAndFollowupToolsHaveNoProject(t *testing.T) {
	fixture := newShortLivedFixture(t)

	body := postAs(t, fixture.handler, "main-token", listRequest)

	var decoded struct {
		Result struct {
			Tools []struct {
				Name        string          `json:"name"`
				Description string          `json:"description"`
				InputSchema json.RawMessage `json:"inputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(body), &decoded); err != nil {
		t.Fatalf("body %s: %v", body, err)
	}
	checked := 0
	for _, tool := range decoded.Result.Tools {
		switch tool.Name {
		case "schedule_add", "schedule_edit", "followup_add":
			checked++
			if strings.Contains(tool.Description+string(tool.InputSchema), "project") {
				t.Errorf("%s names a project: %s %s", tool.Name, tool.Description, tool.InputSchema)
			}
		}
	}
	if checked != 3 {
		t.Fatalf("checked %d tools", checked)
	}
}
