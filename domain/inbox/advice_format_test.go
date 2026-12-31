package inbox_test

import (
	"html"
	"strings"
	"testing"
	"unicode/utf8"

	"telebrain/domain/inbox"
)

const noticeFooter = "\n\n（直接回覆此訊息以接續討論）"

// shown is the text Telegram displays for the HTML of a notice.
func shown(notice string) string {
	return html.UnescapeString(strings.NewReplacer("<b>", "", "</b>", "", "<pre>", "", "</pre>", "").Replace(notice))
}

func suggestion() inbox.AdviceAnalysisResult {
	return inbox.AdviceAnalysisResult{
		Decision: inbox.DecisionSuggest, Summary: "確認範圍", Facts: []string{"事實"}, Questions: []string{"哪些模式？", "第二題"},
		NextStep: "確認活動範圍", ReplyDraft: strPtr("好的"),
	}
}

// Feature: 主場建議通知文字
//
//	Scenario: 完整通知
//	  Given 有來源標題、問題與回覆草稿的建議
//	  When 呼叫 FormatInboxAdviceNotification
//	  Then 文字依固定版型輸出
//
// spectra-scenario: inbox-proactive-advice / Action notification
// spectra-scenario: inbox-proactive-advice / Empty parts are left out
func Test_FormatInboxAdviceNotification_Layout(t *testing.T) {
	batch := testBatch(20, 500)
	batch.SourceChatTitle = strPtr("營運討論群")
	batch.SourceThreadTitle = strPtr("活動名單")
	got := inbox.FormatInboxAdviceNotification(batch, suggestion(), 4096)
	want := "<b>確認範圍</b>\n營運討論群 › 活動名單 · A-20\n\n👉 確認活動範圍\n\n確認範圍\n\n待釐清：\n• 哪些模式？\n• 第二題\n\n回覆草稿（點一下複製）：\n<pre>好的</pre>" + noticeFooter
	if got != want {
		t.Fatalf("notification =\n%s\nwant\n%s", got, want)
	}

	plain := inbox.AdviceAnalysisResult{Decision: inbox.DecisionSuggest, Summary: "s", NextStep: "n", ReplyDraft: strPtr("  ")}
	got = inbox.FormatInboxAdviceNotification(batch, plain, 4096)
	want = "<b>s</b>\n營運討論群 › 活動名單 · A-20\n\n👉 n\n\ns" + noticeFooter
	if got != want {
		t.Fatalf("notification without questions and draft =\n%s\nwant\n%s", got, want)
	}
}

// Feature: 主場建議通知文字
//
//	Scenario: 來源標題缺失或需要正規化
//	  Given 沒有標題、標題含換行與空白、標題只有空白、沒有話題鍵
//	  When 呼叫 FormatInboxAdviceNotification
//	  Then 缺標題以聊天與話題 id 代替；標題內的空白壓成單一空格；沒有話題鍵時不顯示話題
func Test_FormatInboxAdviceNotification_Source(t *testing.T) {
	batch := testBatch(20, 500)
	batch.SourceChatID = 111
	batch.SourceThreadKey = "6"
	if got := inbox.FormatInboxAdviceNotification(batch, suggestion(), 4096); !strings.Contains(got, "\nChat 111（名稱暫時無法取得） › 話題 6（名稱暫時無法取得） · A-20\n") {
		t.Fatalf("fallback source missing: %s", got)
	}
	batch.SourceChatTitle = strPtr("  營運\n討論群  ")
	batch.SourceThreadTitle = strPtr(" ")
	batch.SourceThreadKey = ""
	got := inbox.FormatInboxAdviceNotification(batch, suggestion(), 4096)
	if !strings.Contains(got, "\n營運 討論群 · A-20\n") || strings.Contains(got, "話題") {
		t.Fatalf("topic-less source wrong: %s", got)
	}
}

// Feature: 主場建議通知文字
//
//	Scenario: 受限於平台訊息長度
//	  Given 超長的標題與下一步，長度上限 0、1、20、100、512、4096
//	  When 呼叫 FormatInboxAdviceNotification
//	  Then 字元數不超過上限；上限 512 以上時內文以 " [TRUNCATED]" 結尾並保留頁尾
func Test_FormatInboxAdviceNotification_Limits(t *testing.T) {
	batch := testBatch(20, 500)
	batch.SourceChatTitle = strPtr(strings.Repeat("中文🧠", 2000))
	batch.SourceThreadTitle = strPtr(strings.Repeat("活動\n名單", 2000))
	result := suggestion()
	result.NextStep = strings.Repeat("詳細確認", 2000)
	for _, limit := range []int{0, 1, 20, 100, 512, 4096} {
		got := inbox.FormatInboxAdviceNotification(batch, result, limit)
		if count := utf8.RuneCountInString(shown(got)); count > limit {
			t.Fatalf("limit %d: length = %d", limit, count)
		}
		if limit >= 512 && (!strings.Contains(got, " [TRUNCATED]"+noticeFooter) || !strings.HasSuffix(got, noticeFooter)) {
			t.Fatalf("limit %d: marker or footer missing", limit)
		}
	}

	short := suggestion()
	exact := inbox.FormatInboxAdviceNotification(batch, short, 4096)
	if utf8.RuneCountInString(shown(exact)) > 4096 {
		t.Fatal("test setup: notification must fit")
	}
	if got := inbox.FormatInboxAdviceNotification(batch, short, utf8.RuneCountInString(shown(exact))); got != exact {
		t.Fatal("a notification that fits the limit exactly must stay whole")
	}
}

// Feature: 主場建議通知文字
//
//	Scenario: 截斷後仍是 header + 內文前段 + 標記 + 頁尾
//	  Given 內文超過上限 60 字元
//	  When 呼叫 FormatInboxAdviceNotification
//	  Then 結果恰為 60 字元，且以頁尾結束
func Test_FormatInboxAdviceNotification_TruncatedShape(t *testing.T) {
	batch := testBatch(20, 500)
	batch.SourceChatTitle = strPtr("群")
	batch.SourceThreadKey = ""
	result := inbox.AdviceAnalysisResult{Decision: inbox.DecisionSuggest, Title: "短", Summary: strings.Repeat("長", 200), NextStep: "n", Questions: []string{"q"}}
	got := inbox.FormatInboxAdviceNotification(batch, result, 60)
	wantPrefix := "<b>短</b>\n群 · A-20\n\n👉 n\n\n長"
	if utf8.RuneCountInString(shown(got)) != 60 || !strings.HasPrefix(got, wantPrefix) || !strings.HasSuffix(got, "長 [TRUNCATED]"+noticeFooter) {
		t.Fatalf("notification = %q (%d characters)", got, utf8.RuneCountInString(got))
	}
}

// Feature: 已結束建議的主場短句
//
//	Scenario: 保留 id 與來源，不含原建議內容
//	  Given 有標題的建議，或沒有標題的建議，長度上限 4096 與 10
//	  When 呼叫 FormatResolvedAdviceNotice
//	  Then 輸出固定短句，並截到上限字元數
//
// spectra-scenario: inbox-proactive-advice / Resolved notification
func Test_FormatResolvedAdviceNotice(t *testing.T) {
	batch := testBatch(20, 500)
	batch.SourceChatTitle = strPtr("營運討論群")
	batch.SourceThreadTitle = strPtr("活動名單")
	if got, want := inbox.FormatResolvedAdviceNotice(batch, 4096), "<b>已結束</b>：你已在來源聊天處理\n營運討論群 › 活動名單 · A-20"; got != want {
		t.Fatalf("notice = %q", got)
	}
	batch.SourceChatTitle = nil
	batch.SourceChatID = -100
	batch.SourceThreadKey = ""
	if got, want := inbox.FormatResolvedAdviceNotice(batch, 4096), "<b>已結束</b>：你已在來源聊天處理\nChat -100（名稱暫時無法取得） · A-20"; got != want {
		t.Fatalf("notice without title = %q", got)
	}
	if got := inbox.FormatResolvedAdviceNotice(batch, 10); utf8.RuneCountInString(shown(got)) != 10 {
		t.Fatalf("notice = %q, want 10 characters", got)
	}
	if got := inbox.FormatResolvedAdviceNotice(batch, 0); got != "" {
		t.Fatalf("notice = %q, want empty", got)
	}
}

// Feature: 來源標題整理
//
//	Scenario: 空白正規化與長度上限
//	  Given 缺少、空白、含換行、超過 160 字元的標題
//	  When 呼叫 DisplayTitle
//	  Then 缺少或全空白回 false；其餘壓成單一空格並截到 160 字元
func Test_DisplayTitle(t *testing.T) {
	tests := []struct {
		name   string
		title  *string
		want   string
		wantOK bool
	}{
		{name: "nil", title: nil},
		{name: "blank", title: strPtr(" \n\t ")},
		{name: "empty", title: strPtr("")},
		{name: "plain", title: strPtr("營運"), want: "營運", wantOK: true},
		{name: "whitespace runs", title: strPtr("  營運\n\n討論\t群  "), want: "營運 討論 群", wantOK: true},
		{name: "unicode space", title: strPtr("a　b"), want: "a b", wantOK: true},
		{name: "too long", title: strPtr(strings.Repeat("字", 200)), want: strings.Repeat("字", 160), wantOK: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, ok := inbox.DisplayTitle(testCase.title)
			if got != testCase.want || ok != testCase.wantOK {
				t.Fatalf("DisplayTitle = (%q, %v), want (%q, %v)", got, ok, testCase.want, testCase.wantOK)
			}
		})
	}
}

// Feature: 主場建議通知文字
//
//	Scenario: 第一行帶短標題，摘要照舊在內文；知會類有前綴
//	  Given 標題「Paul 要新版 mock」、兩句摘要的建議
//	  When 格式化通知
//	  Then 第一行是粗體的「Paul 要新版 mock」，內文有完整摘要；知會類的標題前有【知會】
//
// spectra-scenario: inbox-proactive-advice / New Advice shows its title
func Test_FormatInboxAdviceNotification_FirstLineCarriesTheTitle(t *testing.T) {
	result := suggestion()
	result.Title, result.Summary = "Paul 要新版 mock", "Paul 要求用最新版重做 mock。希望本週內給。"
	informational := result
	informational.Kind = inbox.KindFYI

	got := inbox.FormatInboxAdviceNotification(testBatch(20, 500), result, 4096)
	known := inbox.FormatInboxAdviceNotification(testBatch(20, 500), informational, 4096)

	if !strings.HasPrefix(got, "<b>Paul 要新版 mock</b>\n") || !strings.Contains(got, "\n\nPaul 要求用最新版重做 mock。希望本週內給。") || !strings.HasPrefix(known, "<b>【知會】Paul 要新版 mock</b>\n") {
		t.Fatalf("notification =\n%s\n%s", got, known)
	}
}

// Feature: 主場建議通知文字
//
//	Scenario: 內容裡的標記照原文顯示，截斷不會切壞標籤或跳脫序列
//	  Given 標題、來源、草稿帶 <、>、& 與 </pre> 的建議
//	  When 以足夠的上限，以及從頁首放得下起的每個較小上限格式化
//	  Then 內容都已跳脫；每個上限下標籤成對、顯示的字元數不超過上限
//
// spectra-scenario: inbox-proactive-advice / Markup in the content is shown as text
// spectra-scenario: inbox-proactive-advice / Long content keeps title, source and footer
func Test_FormatInboxAdviceNotification_EscapesTheContent(t *testing.T) {
	batch := testBatch(20, 500)
	batch.SourceThreadKey = ""
	batch.SourceChatTitle = strPtr("R&D <群>")
	result := inbox.AdviceAnalysisResult{Decision: inbox.DecisionSuggest, Title: "a <b> & c", Summary: "s", NextStep: "n", ReplyDraft: strPtr("x </pre> & y")}

	full := inbox.FormatInboxAdviceNotification(batch, result, 4096)

	want := "<b>a &lt;b&gt; &amp; c</b>\nR&amp;D &lt;群&gt; · A-20\n\n👉 n\n\ns\n\n回覆草稿（點一下複製）：\n<pre>x &lt;/pre&gt; &amp; y</pre>" + noticeFooter
	if full != want {
		t.Fatalf("notification =\n%s\nwant\n%s", full, want)
	}
	for limit := range utf8.RuneCountInString(shown(full)) {
		got := inbox.FormatInboxAdviceNotification(batch, result, limit)
		if strings.Count(got, "<b>") != strings.Count(got, "</b>") || strings.Count(got, "<pre>") != strings.Count(got, "</pre>") ||
			utf8.RuneCountInString(shown(got)) > limit || strings.Count(got, "&") != strings.Count(got, "&lt;")+strings.Count(got, "&gt;")+strings.Count(got, "&amp;") {
			t.Fatalf("limit %d: %q", limit, got)
		}
	}
}

// Feature: 主場建議通知文字
//
//	Scenario: 知會列出要記的內容，沒有標籤與有效期就不列；一般建議帶草稿也不列
//	  Given 知會與一般建議，記憶草稿沒有標籤與有效期
//	  When 格式化通知
//	  Then 知會有「要記的內容」與標題、內容，沒有「標籤」「有效到」；一般建議沒有這一段
func Test_FormatInboxAdviceNotification_Memo(t *testing.T) {
	result := inbox.AdviceAnalysisResult{Decision: inbox.DecisionSuggest, Kind: inbox.KindFYI, Title: "部署", Summary: "s", Memo: &inbox.AdviceMemo{Title: "部署時間", Content: "週五 18:00"}}
	action := result
	action.Kind = inbox.KindAction

	got := inbox.FormatInboxAdviceNotification(testBatch(20, 500), result, 4096)

	if !strings.HasSuffix(got, "\n\ns\n\n要記的內容：\n部署時間\n週五 18:00"+noticeFooter) {
		t.Fatalf("notification =\n%s", got)
	}
	if other := inbox.FormatInboxAdviceNotification(testBatch(20, 500), action, 4096); strings.Contains(other, "要記的內容") {
		t.Fatalf("action notification =\n%s", other)
	}
}
