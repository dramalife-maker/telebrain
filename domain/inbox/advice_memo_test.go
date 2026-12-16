package inbox_test

import (
	"encoding/json"
	"strings"
	"testing"

	"telebrain/domain/inbox"
)

const fyiResult = `{"decision":"suggest","title":"部署時間","kind":"fyi","summary":"Amy 同步 v2.3 部署時間","facts":[],"questions":[],"next_step":"","reply_draft":null,
	"memo":{"title":" ProjectX v2.3 部署時間 ","content":"2026-12-11 18:00 部署","tag":null,"expires_at":"2026-12-12"}}`

// Feature: 知會建議與記憶草稿
//
//	Scenario: 知會結果只需要摘要與記憶草稿；缺 kind 視為待辦
//	  Given 一筆 fyi 輸出（沒有問題、草稿、下一步）與一筆沒有 kind 的待辦輸出
//	  When 解析
//	  Then fyi 通過且草稿欄位去空白；沒有 kind 的存成 action；兩者序列化都帶 kind
//
// spectra-scenario: inbox-proactive-advice / Shared information becomes an informational suggestion
// spectra-scenario: inbox-proactive-advice / Result without kind is an action
func Test_ParseAndValidateAdvice_Kinds(t *testing.T) {
	informational, informationalErr := inbox.ParseAndValidateAdvice(fyiResult, nil)
	plain, plainErr := inbox.ParseAndValidateAdvice(`{"decision":"suggest","title":"t","summary":"s","next_step":"n","questions":["q"]}`, nil)

	if informationalErr != nil || plainErr != nil {
		t.Fatal(informationalErr, plainErr)
	}
	want := inbox.AdviceMemo{Title: "ProjectX v2.3 部署時間", Content: "2026-12-11 18:00 部署", ExpiresAt: "2026-12-12"}
	if informational.Kind != inbox.KindFYI || informational.Memo == nil || *informational.Memo != want {
		t.Fatalf("fyi = %q %+v", informational.Kind, informational.Memo)
	}
	encoded, err := plain.JSON()
	if err != nil || plain.Kind != inbox.KindAction || plain.Memo != nil || !strings.Contains(string(encoded), `"kind":"action"`) {
		t.Fatalf("plain = %+v, JSON %s, %v", plain, encoded, err)
	}
}

// Feature: 知會建議與記憶草稿
//
//	Scenario: 不合規則的知會與記憶草稿使分析失敗
//	  Given 各種缺草稿、草稿超限、skip 帶草稿、未知 kind、總字數超限的輸出
//	  When 解析
//	  Then 全部回錯誤
//
// spectra-scenario: inbox-proactive-advice / Informational suggestion without memo fails
// spectra-scenario: inbox-proactive-advice / Malformed output is not sent
func Test_ParseAndValidateAdvice_RejectsMemo_Table(t *testing.T) {
	long := func(count int) string { return strings.Repeat("字", count) }
	fyi := func(memo string) string {
		return `{"decision":"suggest","kind":"fyi","summary":"s","memo":` + memo + `}`
	}
	tests := []struct{ name, raw string }{
		{name: "fyi without memo", raw: fyi("null")},
		{name: "fyi without title", raw: fyi(`{"title":" ","content":"c"}`)},
		{name: "fyi without content", raw: fyi(`{"title":"t","content":" "}`)},
		{name: "fyi without summary", raw: `{"decision":"suggest","kind":"fyi","summary":"","memo":{"title":"t","content":"c"}}`},
		{name: "title over 60", raw: fyi(`{"title":"` + long(61) + `","content":"c"}`)},
		{name: "content over 1200", raw: fyi(`{"title":"t","content":"` + long(1201) + `"}`)},
		{name: "tag over 30", raw: fyi(`{"title":"t","content":"c","tag":"` + long(31) + `"}`)},
		{name: "malformed expiry", raw: fyi(`{"title":"t","content":"c","expires_at":"2026/12/12"}`)},
		{name: "action memo over limits", raw: `{"decision":"suggest","summary":"s","next_step":"n","questions":["q"],"memo":{"title":"` + long(61) + `","content":"c"}}`},
		{name: "action still needs next_step", raw: `{"decision":"suggest","kind":"action","summary":"s","questions":["q"],"memo":{"title":"t","content":"c"}}`},
		{name: "skip with memo", raw: `{"decision":"skip","memo":{"title":"t","content":"c"}}`},
		{name: "unknown kind", raw: `{"decision":"suggest","kind":"todo","summary":"s","next_step":"n","questions":["q"]}`},
		{name: "memo counts toward the total", raw: `{"decision":"suggest","kind":"fyi","summary":"` + long(3000) + `","memo":{"title":"t","content":"` + long(1100) + `"}}`},
	}
	for _, testCase := range tests {
		if got, err := inbox.ParseAndValidateAdvice(testCase.raw, nil); err == nil {
			t.Errorf("%s was accepted: %+v", testCase.name, got)
		}
	}
}

// Feature: 記憶草稿的標籤
//
//	Scenario: 沒給標籤時取話題名，其次聊天名，截 30 字
//	  Given 有話題名、只有聊天名、名稱很長、都沒有名稱的批次
//	  When 取補標籤
//	  Then 依序得到話題名、聊天名、前 30 字、空字串
//
// spectra-scenario: inbox-proactive-advice / Shared information becomes an informational suggestion
func Test_AdviceBatch_MemoTag_Table(t *testing.T) {
	tests := []struct {
		name        string
		chat, topic *string
		want        string
	}{
		{name: "topic", chat: strPtr("開發群"), topic: strPtr(" 部署 "), want: "部署"},
		{name: "chat", chat: strPtr("ProjectX 開發群"), topic: strPtr("  "), want: "ProjectX 開發群"},
		{name: "long", chat: strPtr(strings.Repeat("群", 40)), want: strings.Repeat("群", 30)},
		{name: "none", want: ""},
	}
	for _, testCase := range tests {
		batch := inbox.AdviceBatch{SourceChatTitle: testCase.chat, SourceThreadTitle: testCase.topic}
		if got := batch.MemoTag(); got != testCase.want {
			t.Errorf("%s: MemoTag = %q, want %q", testCase.name, got, testCase.want)
		}
	}
}

// Feature: 初次分析 prompt
//
//	Scenario: 指示知會與記憶草稿
//	  Given 任意快照
//	  When 組 prompt
//	  Then schema 列出 kind 與 memo，並說明同步給擁有者、不需回應的資訊用 fyi
//
// spectra-scenario: inbox-proactive-advice / Shared information becomes an informational suggestion
func Test_BuildAdvicePrompt_DescribesInformationalResults(t *testing.T) {
	prompt := inbox.BuildAdvicePrompt("snapshot", nil, nil)

	for _, want := range []string{
		"\"kind\": \"action\" | \"fyi\" | \"track\",\n",
		"\"memo\": {\"title\": \"one sentence stating the point\", \"content\": \"what to remember\", \"tag\": \"project or topic, or null\", \"expires_at\": \"YYYY-MM-DD, or null\"},\n",
		"- Information shared with the owner (mentioning or addressing the owner) that needs no response or action is a \"suggest\" of kind \"fyi\".",
		"- For kind \"fyi\", summary and memo (title and content) must be non-empty; next_step may be \"\", questions [] and reply_draft null.",
		"- For \"skip\" and \"duplicate\", set memo and tracking to null.",
		"memo.title must be at most 60 characters, memo.content at most 1200 and memo.tag at most 30.",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
}

// Feature: 提議修改記憶草稿與卡片類型
//
//	Scenario: 採用時換掉 memo 與 kind；指紋納入兩者，舊結果與寫明 action 的指紋相同
//	  Given 帶 memo 與 kind 的提議與現有結果
//	  When 套用提議、比較指紋
//	  Then 結果換成新 memo 與 kind、其他欄位不動；改到期日或改成知會指紋就不同；沒有 kind 與 kind=action 指紋相同
//
// spectra-scenario: inbox-advice-thread / Discussion proposes a new expiry
// spectra-scenario: inbox-advice-thread / Discussion proposes turning an informational Advice into an action
func Test_AdviceProposal_MemoAndKind(t *testing.T) {
	stored := `{"decision":"suggest","kind":"fyi","summary":"s","memo":{"title":"t","content":"c","expires_at":"2026-12-12"}}`
	action := inbox.KindAction
	proposal := inbox.AdviceProposal{Memo: &inbox.AdviceMemo{Title: "t", Content: "c", ExpiresAt: "2026-12-13"}, Kind: &action}
	content := map[string]any{}
	if err := json.Unmarshal([]byte(stored), &content); err != nil {
		t.Fatal(err)
	}

	proposal.Apply(content)
	encoded, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	var applied inbox.AdviceAnalysisResult
	if err := json.Unmarshal(encoded, &applied); err != nil {
		t.Fatal(err)
	}

	if !proposal.HasContent() || applied.Summary != "s" || applied.Kind != inbox.KindAction || applied.Memo == nil || applied.Memo.ExpiresAt != "2026-12-13" {
		t.Fatalf("applied = %+v %+v", applied, applied.Memo)
	}
	fingerprint := func(result string) string { return inbox.ContentFingerprint(&result) }
	if fingerprint(stored) == fingerprint(strings.Replace(stored, "12-12", "12-13", 1)) || fingerprint(stored) == fingerprint(strings.Replace(stored, `"fyi"`, `"action"`, 1)) {
		t.Fatal("the fingerprint must follow the memo and the kind")
	}
	if fingerprint(`{"summary":"s"}`) != fingerprint(`{"summary":"s","kind":"action"}`) {
		t.Fatal("an absent kind is action")
	}
}
