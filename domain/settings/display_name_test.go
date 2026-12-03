package settings

import (
	"strings"
	"testing"
)

// Feature: 助理顯示名稱
//
//	Scenario: 沒有 brain.display_name 列時是「助理」；寫出時去頭尾空白，空白不存列並讀回「助理」（assistant-display-name: Assistant display name setting）
//	  Given 沒有任何列的資料；名稱「  小美  」與全空白
//	  When 套用列、寫出列
//	  Then 預設是「助理」；「  小美  」存成「小美」；全空白沒有列，AssistantName 是「助理」
//
// spectra-scenario: assistant-display-name / Default name
func Test_DisplayName_DefaultAndTrim(t *testing.T) {
	var loaded Config
	if _, err := loaded.ApplyRows(map[string]string{}); err != nil {
		t.Fatal(err)
	}
	named, blank := NewFirstRunConfig(), NewFirstRunConfig()
	named.Brain.DisplayName, blank.Brain.DisplayName = "  小美  ", "   "

	setting, found := LookupSetting("brain.display_name")
	if !found {
		t.Fatal("no brain.display_name key")
	}
	text, isStored, err := setting.Encode(named)
	_, isBlankStored, blankErr := setting.Encode(blank)

	if loaded.Brain.DisplayName != "助理" || NewFirstRunConfig().Brain.DisplayName != "助理" {
		t.Fatalf("defaults %q %q", loaded.Brain.DisplayName, NewFirstRunConfig().Brain.DisplayName)
	}
	if err != nil || blankErr != nil || !isStored || text != `"小美"` || isBlankStored {
		t.Fatalf("named %q %v %v, blank stored %v %v", text, isStored, err, isBlankStored, blankErr)
	}
	if blank.Brain.AssistantName() != "助理" || named.Brain.AssistantName() != "小美" {
		t.Fatalf("names %q %q", blank.Brain.AssistantName(), named.Brain.AssistantName())
	}
}

// Feature: 助理顯示名稱
//
//	Scenario: 去空白後超過 20 個字時拒絕儲存，錯誤掛在顯示名稱欄位（assistant-display-name: Assistant display name setting）
//	  Given 21 個中文字、20 個中文字前後加空白
//	  When 儲存前驗證
//	  Then 前者回 brain.display_name 的欄位錯誤，且寫不出列；後者沒有這個錯誤
//
// spectra-scenario: assistant-display-name / Too long
func Test_DisplayName_TooLong_Table(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		refused bool
	}{
		{name: "21 characters", value: strings.Repeat("字", 21), refused: true},
		{name: "20 characters with blanks around", value: "  " + strings.Repeat("字", 20) + "  "},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			config := NewFirstRunConfig()
			config.Brain.DisplayName = testCase.value

			refused := false
			for _, fieldError := range config.ValidateForSave(SaveOptions{}) {
				refused = refused || fieldError.Field == "brain.display_name"
			}
			_, rowsErr := config.SettingRows()

			if refused != testCase.refused || (rowsErr != nil) != testCase.refused {
				t.Fatalf("refused %v, rows %v", refused, rowsErr)
			}
		})
	}
}
