package settings

import (
	"slices"
	"strings"
	"testing"
)

// Feature: 擁有者稱呼設定
//
//	Scenario: 去空白、去空項、不分大小寫去重；超過 10 個或長度不在 2–20 字時指出哪一個
//	  Given 各種稱呼清單
//	  When 正規化與儲存檢查
//	  Then 合格的清單沒有錯誤；不合格的錯誤指名該稱呼
//
// spectra-scenario: inbox-proactive-advice / Too many aliases are refused
func Test_OwnerAliases_NormalizedAndLimited(t *testing.T) {
	normalized := NormalizeOwnerAliases([]string{" Power ", "", "power", "老大"})
	if first := NewFirstRunConfig().Inbox.OwnerAliases; !slices.Equal(normalized, []string{"Power", "老大"}) || first == nil || len(first) != 0 {
		t.Fatalf("normalized %q, first run %#v", normalized, first)
	}
	eleven := []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8", "a9", "b1", "b2"}
	for name, testCase := range map[string]struct {
		aliases []string
		names   string
	}{
		"ten of twenty characters": {[]string{strings.Repeat("字", 20), "ab", "a3", "a4", "a5", "a6", "a7", "a8", "a9", "b1"}, ""},
		"eleven":                   {eleven, "b2"},
		"one character":            {[]string{"Power", "王"}, "王"},
		"twenty one characters":    {[]string{strings.Repeat("長", 21)}, strings.Repeat("長", 21)},
	} {
		config := NewFirstRunConfig()
		config.Inbox.OwnerAliases = testCase.aliases

		var messages []string
		for _, failure := range config.ValidateForSave(SaveOptions{IsPortAvailable: func(uint16) bool { return true }}) {
			if failure.Field == "inbox.owner_aliases" {
				messages = append(messages, failure.Message)
			}
		}

		if testCase.names == "" && len(messages) != 0 || testCase.names != "" && (len(messages) != 1 || !strings.Contains(messages[0], testCase.names)) {
			t.Errorf("%s: %q", name, messages)
		}
	}
}
