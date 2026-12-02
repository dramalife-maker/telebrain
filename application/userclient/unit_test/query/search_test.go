package query_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/application/userclient/query"
	"telebrain/domain/userclient"
)

// pagedAccount is a live connection whose account holds the dialogs, read through DialogPage a page at a time.
type pagedAccount struct {
	userclient.Live
	dialogs []userclient.Dialog
	// fail is the error of every page when set.
	fail error

	mutex sync.Mutex
	pages []int
}

// DialogPage returns the dialogs after the one the cursor names; the cursor carries the index of the next dialog.
func (account *pagedAccount) DialogPage(_ context.Context, cursor *userclient.DialogCursor, limit int) (userclient.DialogPage, error) {
	account.mutex.Lock()
	defer account.mutex.Unlock()
	account.pages = append(account.pages, limit)
	if account.fail != nil {
		return userclient.DialogPage{}, account.fail
	}
	start := 0
	if cursor != nil {
		start = cursor.OffsetID
	}
	end := min(start+limit, len(account.dialogs))
	page := userclient.DialogPage{Dialogs: account.dialogs[start:end]}
	if end < len(account.dialogs) {
		page.Next = &userclient.DialogCursor{OffsetID: end}
	}
	return page, nil
}

func (account *pagedAccount) pageCount() int {
	account.mutex.Lock()
	defer account.mutex.Unlock()
	return len(account.pages)
}

func titled(chatID int64, title string) userclient.Dialog {
	return userclient.Dialog{ChatID: chatID, Title: &title, IsGroup: chatID < 0}
}

// numbered is count dialogs titled "對話 <n>" whose ids are 1000+n.
func numbered(count int) []userclient.Dialog {
	dialogs := make([]userclient.Dialog, 0, count)
	for n := range count {
		dialogs = append(dialogs, titled(int64(1000+n), fmt.Sprintf("對話 %d", n)))
	}
	return dialogs
}

func searchOf(t *testing.T, account *pagedAccount) (*query.SearchDialogs, *userclient.Hub) {
	t.Helper()
	connected, hub, _ := source(true, true)
	hub.SetLive(account)
	return query.NewSearchDialogs(connected), hub
}

func titlesOf(dialogs []userclient.Dialog) []string {
	titles := make([]string, 0, len(dialogs))
	for _, dialog := range dialogs {
		if dialog.Title != nil {
			titles = append(titles, *dialog.Title)
		}
	}
	return titles
}

// Feature: 搜尋整個帳號的對話
//
//	Scenario: 分頁讀完帳號的對話，找得到不在最近清單裡的群組（inbox-capture: Search finds an older group）
//	  Given 帳號有 250 個對話，「舊同事群」是第 180 個，每頁讀 100 個
//	  When 搜尋「舊同事」
//	  Then 回「舊同事群」一筆，connected 為真；每次請求的頁大小是 100
//
// spectra-scenario: inbox-capture / Search finds an older group
func Test_SearchDialogs_ReadsPageByPage(t *testing.T) {
	dialogs := numbered(250)
	dialogs[179] = titled(-100777, "舊同事群")
	account := &pagedAccount{dialogs: dialogs}
	search, _ := searchOf(t, account)

	result, err := search.Handle(t.Context(), "舊同事")

	if err != nil || !result.Connected || len(result.Dialogs) != 1 || result.Dialogs[0].ChatID != -100777 || !result.Dialogs[0].IsGroup {
		t.Fatalf("result %+v (%v)", result, err)
	}
	if account.pageCount() != 3 {
		t.Fatalf("pages %v", account.pages)
	}
	for _, size := range account.pages {
		if size != query.SearchPageSize {
			t.Fatalf("page sizes %v", account.pages)
		}
	}
}

// Feature: 搜尋整個帳號的對話
//
//	Scenario: 標題包含關鍵字（不分大小寫）或 chat id 完全相同的才算符合（inbox-capture: Dialog search over the whole account）
//	  Given 對話「Alpha Team」(-1001)、「小美」(42)、「Beta」(420)
//	  When 搜尋「alpha」、「42」、「-1001」
//	  Then 分別回 Alpha Team；回小美（id 相同），不含 id 420 的 Beta；回 Alpha Team
func Test_SearchDialogs_MatchesTitleOrChatID(t *testing.T) {
	account := &pagedAccount{dialogs: []userclient.Dialog{titled(-1001, "Alpha Team"), titled(42, "小美"), titled(420, "Beta")}}
	search, _ := searchOf(t, account)

	byTitle, _ := search.Handle(t.Context(), " alpha ")
	byID, _ := search.Handle(t.Context(), "42")
	byGroupID, _ := search.Handle(t.Context(), "-1001")

	if got := titlesOf(byTitle.Dialogs); len(got) != 1 || got[0] != "Alpha Team" {
		t.Fatalf("by title %v", got)
	}
	if got := titlesOf(byID.Dialogs); len(got) != 1 || got[0] != "小美" {
		t.Fatalf("by id %v", got)
	}
	if got := titlesOf(byGroupID.Dialogs); len(got) != 1 || got[0] != "Alpha Team" {
		t.Fatalf("by group id %v", got)
	}
}

// Feature: 搜尋整個帳號的對話
//
//	Scenario: 最多讀 1000 個對話、最多回 50 筆（inbox-capture: Dialog search over the whole account）
//	  Given 帳號有 1500 個對話，標題都含「對話」，第 1200 個標題是「尾端群」
//	  When 搜尋「對話」與「尾端」
//	  Then 前者回 50 筆；後者沒有結果（超過 1000 個的不讀）；請求的頁數是 10
func Test_SearchDialogs_Limits(t *testing.T) {
	dialogs := numbered(1500)
	dialogs[1199] = titled(-5, "尾端群")
	account := &pagedAccount{dialogs: dialogs}
	search, _ := searchOf(t, account)

	many, _ := search.Handle(t.Context(), "對話")
	tail, _ := search.Handle(t.Context(), "尾端")

	if len(many.Dialogs) != query.SearchResultLimit || len(tail.Dialogs) != 0 {
		t.Fatalf("many %d, tail %d", len(many.Dialogs), len(tail.Dialogs))
	}
	if account.pageCount() != 10 {
		t.Fatalf("pages %d", account.pageCount())
	}
}

// Feature: 搜尋整個帳號的對話
//
//	Scenario: 空白或超過 100 字的搜尋文字被拒絕，不叫 Telegram（inbox-capture: Dialog search over the whole account）
//	  Given 已連線的帳號
//	  When 搜尋空字串、只有空白、101 個字
//	  Then 都回 InvalidSearchError；沒有請求任何對話頁
func Test_SearchDialogs_RefusesUnusableText(t *testing.T) {
	account := &pagedAccount{dialogs: numbered(3)}
	search, _ := searchOf(t, account)

	for _, text := range []string{"", "   ", strings.Repeat("字", 101)} {
		_, err := search.Handle(t.Context(), text)
		if _, invalid := errors.AsType[*query.InvalidSearchError](err); !invalid {
			t.Fatalf("%q: %v", text, err)
		}
	}
	if _, err := search.Handle(t.Context(), strings.Repeat("字", 100)); err != nil {
		t.Fatalf("100 characters: %v", err)
	}
	if account.pageCount() != 1 {
		t.Fatalf("pages %d", account.pageCount())
	}
}

// Feature: 搜尋整個帳號的對話
//
//	Scenario: 未連線回 connected 為假與空清單，不叫 Telegram（inbox-capture: Not connected）
//	  Given 登入旗標或 session 無效的設定，hub 仍有活連線
//	  When 搜尋「x」
//	  Then connected 為假、沒有對話、沒有請求任何對話頁
//
// spectra-scenario: inbox-capture / Not connected
func Test_SearchDialogs_NotConnected(t *testing.T) {
	account := &pagedAccount{dialogs: numbered(3)}
	offline, hub, _ := source(true, false)
	hub.SetLive(account)

	result, err := query.NewSearchDialogs(offline).Handle(t.Context(), "x")

	if err != nil || result.Connected || len(result.Dialogs) != 0 || account.pageCount() != 0 {
		t.Fatalf("result %+v (%v), pages %d", result, err, account.pageCount())
	}
}

// Feature: 搜尋整個帳號的對話
//
//	Scenario: 五分鐘內的連續搜尋重用已讀的清單；過期或斷線後重讀（inbox-capture: Repeated searches reuse the list）
//	  Given 一次搜尋已讀過清單
//	  When 再搜另一個關鍵字；把清單改成六分鐘前讀的再搜；斷線（收回活連線並清除）後換新連線再搜
//	  Then 第二次不請求頁；過期那次重新請求；新連線那次也重新請求
//
// spectra-scenario: inbox-capture / Repeated searches reuse the list
func Test_SearchDialogs_ReusesTheListUntilItExpiresOrTheConnectionEnds(t *testing.T) {
	account := &pagedAccount{dialogs: numbered(30)}
	search, hub := searchOf(t, account)
	if _, err := search.Handle(t.Context(), "對話 1"); err != nil {
		t.Fatal(err)
	}
	afterFirst := account.pageCount()

	if _, err := search.Handle(t.Context(), "對話 2"); err != nil {
		t.Fatal(err)
	}
	afterReuse := account.pageCount()
	hub.StoreAccountDialogs(account, numbered(30), time.Now().Add(-6*time.Minute))
	if _, err := search.Handle(t.Context(), "對話 3"); err != nil {
		t.Fatal(err)
	}
	afterExpiry := account.pageCount()

	hub.SetLive(nil)
	hub.ClearDialogs()
	reconnected := &pagedAccount{dialogs: numbered(30)}
	hub.SetLive(reconnected)
	if _, err := search.Handle(t.Context(), "對話 4"); err != nil {
		t.Fatal(err)
	}

	if afterFirst != 1 || afterReuse != 1 || afterExpiry != 2 || reconnected.pageCount() != 1 {
		t.Fatalf("pages: first %d, reuse %d, expiry %d, reconnected %d", afterFirst, afterReuse, afterExpiry, reconnected.pageCount())
	}
}

// Feature: 搜尋整個帳號的對話
//
//	Scenario: 讀到一半連線結束，讀到的清單不留在 hub（inbox-capture: Dialog search over the whole account）
//	  Given 一個活連線，搜尋時它被收回
//	  When 用已收回的連線存清單
//	  Then hub 不保留這份清單
func Test_Hub_IgnoresAnAccountListFromAnEndedConnection(t *testing.T) {
	account := &pagedAccount{}
	hub := userclient.NewHub()
	hub.SetLive(account)
	hub.SetLive(nil)

	hub.StoreAccountDialogs(account, numbered(3), time.Now())

	if _, kept := hub.AccountDialogs(time.Now().Add(-time.Minute)); kept {
		t.Fatal("the list of an ended connection was kept")
	}
}

// Feature: 搜尋整個帳號的對話
//
//	Scenario: Telegram 的錯誤不吞掉：flood wait 保留等待秒數，其他錯誤帶說明；失敗不快取（inbox-capture: Dialog search over the whole account）
//	  Given 第一頁就失敗的帳號：先是 flood wait 30 秒，再是一般錯誤，最後恢復
//	  When 各搜尋一次
//	  Then 第一次是帶 30 秒的 FloodWaitError，第二次的錯誤文字說明讀取失敗，第三次成功
func Test_SearchDialogs_ReportsTelegramFailures(t *testing.T) {
	account := &pagedAccount{dialogs: numbered(3), fail: &userclient.FloodWaitError{Seconds: 30}}
	search, _ := searchOf(t, account)

	_, floodErr := search.Handle(t.Context(), "對話")
	account.fail = errors.New("rpc error")
	_, otherErr := search.Handle(t.Context(), "對話")
	account.fail = nil
	recovered, recoveredErr := search.Handle(t.Context(), "對話")

	if wait, isWait := errors.AsType[*userclient.FloodWaitError](floodErr); !isWait || wait.Seconds != 30 || !strings.Contains(floodErr.Error(), "30 秒") {
		t.Fatalf("flood wait: %v", floodErr)
	}
	if otherErr == nil || !strings.Contains(otherErr.Error(), "讀取對話清單失敗") {
		t.Fatalf("other: %v", otherErr)
	}
	if recoveredErr != nil || len(recovered.Dialogs) != 3 {
		t.Fatalf("recovered %+v (%v)", recovered, recoveredErr)
	}
}

// Feature: 搜尋整個帳號的對話
//
//	Scenario: 已登入但活連線還沒建立（或不支援分頁）時回錯誤，不是空結果（inbox-capture: Dialog search over the whole account）
//	  Given 設定顯示已連線，hub 沒有活連線
//	  When 搜尋「x」
//	  Then 回錯誤，提示稍後再試
func Test_SearchDialogs_NoLiveConnectionYet(t *testing.T) {
	connected, _, _ := source(true, true)

	_, err := query.NewSearchDialogs(connected).Handle(t.Context(), "x")

	if err == nil || !strings.Contains(err.Error(), "稍後再試") {
		t.Fatalf("err %v", err)
	}
}
