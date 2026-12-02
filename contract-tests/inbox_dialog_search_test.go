package contracttests

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Feature: 搜尋整個帳號的對話
//
//	Scenario: 沒有登入使用者帳號時回 connected 為假與空清單；搜尋文字空白或超過 100 字回 400 與 error
//
//	對應 inbox-capture Dialog search over the whole account 與 Not connected
//
// spectra-scenario: inbox-capture / Not connected
func Test_InboxDialogSearch_NotConnectedAndInvalidQuery(t *testing.T) {
	verifies(t, "inbox-capture", "Dialog search over the whole account")

	ctx, inst := startInstance(t)

	offline := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/settings/api/inbox/search-dialogs?q="+url.QueryEscape("舊同事"), nil).DecodeObject(t)
	if dialogs, isList := offline["dialogs"].([]any); offline["ok"] != true || offline["connected"] != false || !isList || len(dialogs) != 0 {
		t.Fatalf("not connected = %v", offline)
	}
	for name, query := range map[string]string{"blank": "%20", "too long": strings.Repeat("a", 101), "missing": ""} {
		refused := inst.Console.Expect(ctx, t, http.StatusBadRequest, http.MethodGet, "/settings/api/inbox/search-dialogs?q="+query, nil).DecodeObject(t)
		if message, _ := refused["error"].(string); refused["ok"] != false || message == "" {
			t.Fatalf("%s = %v", name, refused)
		}
	}
}
