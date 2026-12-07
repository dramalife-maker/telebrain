package inbox_test

import (
	"encoding/json"
	"strings"
	"testing"

	"telebrain/domain/inbox"
)

const titledBody = `"summary":"摘要","facts":["f"],"questions":["q？"],"next_step":"下一步","reply_draft":null`

// Feature: 建議的短標題
//
//	Scenario: suggest 一定要有標題；超過 20 字截成 20 字並記下被截；skip 與 duplicate 不得有標題
//	  Given 各種分析輸出
//	  When 解析
//	  Then 缺標題、空白標題失敗；30 字標題只留前 20 字且 Trimmed 記 title；換行折成空白；skip／duplicate 帶標題失敗
//
// spectra-scenario: inbox-proactive-advice / Long title is cut
func Test_ParseAndValidateAdvice_Title(t *testing.T) {
	allowed := map[int64]struct{}{5: {}}
	parse := func(body string) (inbox.AdviceAnalysisResult, error) {
		return inbox.ParseAndValidateAdvice(`{`+body+`}`, allowed)
	}
	long := strings.Repeat("長", 30)

	cut, cutErr := parse(`"decision":"suggest","title":"` + long + `",` + titledBody)
	folded, foldedErr := parse(`"decision":"suggest","title":" Paul 要\n新版 mock ",` + titledBody)

	if cutErr != nil || cut.Title != strings.Repeat("長", 20) || len(cut.Trimmed) != 1 || cut.Trimmed[0] != (inbox.TrimmedList{Name: "title", Count: 30}) {
		t.Fatalf("cut %+v %v", cut, cutErr)
	}
	if foldedErr != nil || folded.Title != "Paul 要 新版 mock" {
		t.Fatalf("folded %q %v", folded.Title, foldedErr)
	}
	for name, body := range map[string]string{
		"suggest without title": `"decision":"suggest",` + titledBody,
		"suggest blank title":   `"decision":"suggest","title":"  ",` + titledBody,
		"suggest null title":    `"decision":"suggest","title":null,` + titledBody,
		"skip with title":       `"decision":"skip","title":"x","summary":"","facts":[],"questions":[],"next_step":""`,
		"duplicate with title":  `"decision":"duplicate","title":"x","duplicate_of":5,"summary":"","facts":[],"questions":[],"next_step":""`,
	} {
		if _, err := parse(body); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := parse(`"decision":"skip","title":"","summary":"","facts":[],"questions":[],"next_step":""`); err != nil {
		t.Errorf("skip with an empty title: %v", err)
	}
}

// Feature: 建議的短標題
//
//	Scenario: prompt 要求寫標題；重新評估要求沒轉向就沿用，update 給的標題同樣限 20 字，沒給就是空
//	  Given 初次分析與兩種重新評估
//	  When 組 prompt、解析 update
//	  Then 初次分析的 schema 與規則提到 title；重新評估 prompt 要求沿用目前標題；update 的長標題被截、沒給時為空
func Test_AdviceTitle_PromptsAndReevalUpdate(t *testing.T) {
	initial := inbox.BuildAdvicePrompt("s", nil, nil)
	for _, want := range []string{`"title": "short phrase naming the matter, at most 20 characters"`, `For "suggest", title is required`, `For "skip" and "duplicate", set title to "".`} {
		if !strings.Contains(initial, want) {
			t.Errorf("initial prompt lacks %q", want)
		}
	}
	for name, prompt := range map[string]string{
		"single": inbox.BuildReevalPrompt("x", inbox.ReevalWithReply, closeToday),
		"group":  inbox.BuildGroupReevalPrompt("x", levelsOf(inbox.ReevalFollowUp, 1), closeToday),
	} {
		if !strings.Contains(prompt, "keep the current title unless the matter has turned into another one") {
			t.Errorf("%s prompt does not ask to keep the title", name)
		}
	}

	long, longErr := inbox.ParseReevalOutput(`{"decision":"update","title":"`+strings.Repeat("改", 25)+`",`+titledBody+`}`, inbox.ReevalWithReply)
	without, withoutErr := inbox.ParseGroupReevalOutput(`{"assignments":[],"suggestions":[{"advice_id":1,"decision":"update",`+titledBody+`}]}`, []int64{1}, nil, levelsOf(inbox.ReevalWithReply, 1))

	if longErr != nil || long.Update.Title != strings.Repeat("改", 20) || withoutErr != nil || without.Suggestions[0].Update.Title != "" {
		t.Fatalf("long %+v %v, without %+v %v", long.Update, longErr, without.Suggestions, withoutErr)
	}
}

// Feature: 建議的短標題
//
//	Scenario: 顯示標題是 title，沒有就是 summary；提議的標題寫進內容、算進內容指紋；沒有標題的舊資料指紋不變
//	  Given 有標題與沒有標題的結果，以及只改標題的提議
//	  When 取顯示標題、套用提議、算指紋
//	  Then 顯示標題照規則；套用後 title 改變且指紋不同；舊資料的指紋與只含舊欄位時相同
//
// spectra-scenario: inbox-proactive-advice / Old Advice without a title shows its summary
func Test_AdviceTitle_HeadingProposalAndFingerprint(t *testing.T) {
	titled := inbox.AdviceAnalysisResult{Title: "短標題", Summary: "長摘要"}
	old := inbox.AdviceAnalysisResult{Summary: "長摘要"}
	stored := `{"decision":"suggest","summary":"長摘要","facts":[],"questions":[],"next_step":"n"}`
	title := "新標題"
	proposal := inbox.AdviceProposal{Title: &title}
	content := map[string]any{}
	if err := json.Unmarshal([]byte(stored), &content); err != nil {
		t.Fatal(err)
	}

	proposal.Apply(content)
	adopted, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	after := string(adopted)

	if titled.Heading() != "短標題" || old.Heading() != "長摘要" || !proposal.HasContent() || content["title"] != "新標題" {
		t.Fatalf("headings %q %q, content %v", titled.Heading(), old.Heading(), content)
	}
	if inbox.ContentFingerprint(&after) == inbox.ContentFingerprint(&stored) {
		t.Fatal("a new title did not change the fingerprint")
	}
	const fingerprintBeforeTitles = `{"summary":"長摘要","facts":[],"next_step":"n","questions":[],"reply_draft":null}`
	reordered := fingerprintBeforeTitles
	if inbox.ContentFingerprint(&stored) != inbox.ContentFingerprint(&reordered) {
		t.Fatal("a result without a title changed its fingerprint")
	}
}
