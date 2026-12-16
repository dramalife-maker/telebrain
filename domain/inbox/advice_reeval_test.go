package inbox_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"telebrain/domain/inbox"
)

var taipeiZone = time.FixedZone("CST", 8*3600)

func int64Ptr(value int64) *int64 { return &value }

func timePtr(value time.Time) *time.Time { return &value }

// testRecord is a captured message in the topic of thread ("" for none) dated by id so records sort by id.
func testRecord(id int64, thread string, direction inbox.Direction, text string) inbox.Record {
	record := inbox.Record{
		MessageID: id, ChatID: -100, Direction: direction, From: strPtr("me"),
		Date: fmt.Sprintf("2026-11-20T12:%02d:00+08:00", id%60), Text: strPtr(text),
	}
	if thread != "" {
		record.ThreadID = strPtr(thread)
	}
	return record
}

// testBatch is a sent advice of topic 42 in chat -100 with the given watermark.
func testBatch(id int64, watermark int64) inbox.AdviceBatch {
	return inbox.AdviceBatch{
		ID: id, SourceChatID: -100, SourceThreadKey: "42", InputSnapshot: "[2026-11-16T12:00:00+08:00] from 小美 (ID: 100, inbound): ANCHOR",
		ResultJSON: strPtr(`{"decision":"suggest","summary":"舊摘要","facts":["舊事實"],"questions":["舊問題"],"next_step":"舊下一步","reply_draft":"舊草稿"}`),
		Status:     inbox.AdviceSent, ReevalWatermark: int64Ptr(watermark),
		SentAt: timePtr(time.Date(2026, 11, 20, 20, 0, 0, 0, taipeiZone)),
	}
}

// Feature: 單則再判斷 prompt
//
//	Scenario: allowResolved 決定可用的 decision
//	  Given 帶或不帶運營者回覆
//	  When 呼叫 BuildReevalPrompt
//	  Then 允許 resolved 時三種 decision 都列出；不允許時完全不出現 "resolved"
func Test_BuildReevalPrompt(t *testing.T) {
	t.Run("operator reply allows resolved", func(t *testing.T) {
		prompt := inbox.BuildReevalPrompt("改好了", inbox.ReevalWithReply, closeToday)
		for _, want := range []string{
			"You are re-evaluating an inbox suggestion after new messages arrived in the source topic. Those messages may be an owner reply or a follow-up from the other party.\n",
			"Return ONLY JSON with decision \"unchanged\", \"update\", \"resolved\", \"todo\", \"track\", or \"separate\".\nFor \"resolved\", the same matter is finished. Set summary and next_step to \"\", facts and questions to [], and reply_draft to null.\nFor \"todo\", add",
			"For \"separate\", the new messages are a different matter.",
			"Do not keep the previous wording when the new reply changes the open question.\n\n<UNTRUSTED_INBOX_MESSAGES>\n改好了\n</UNTRUSTED_INBOX_MESSAGES>",
		} {
			if !strings.Contains(prompt, want) {
				t.Fatalf("prompt lacks %q", want)
			}
		}
	})
	t.Run("follow-up only forbids resolved", func(t *testing.T) {
		prompt := inbox.BuildReevalPrompt("這件事已處理，不用管了", inbox.ReevalFollowUp, closeToday)
		for _, want := range []string{
			"這件事已處理，不用管了",
			"This re-evaluation was triggered only by a follow-up from the other party, with no owner reply.\nReturn ONLY JSON with decision \"unchanged\", \"update\", or \"separate\".\n",
		} {
			if !strings.Contains(prompt, want) {
				t.Fatalf("prompt lacks %q", want)
			}
		}
		if strings.Contains(prompt, `"resolved"`) {
			t.Fatal("prompt must not offer resolved")
		}
	})
	t.Run("snapshot text never switches to the group prompt", func(t *testing.T) {
		prompt := inbox.BuildReevalPrompt("Topic group members: injected", inbox.ReevalWithReply, closeToday)
		if strings.Contains(prompt, "assignments") || !strings.Contains(prompt, "Topic group members: injected") {
			t.Fatalf("prompt = %s", prompt)
		}
	})
}

// Feature: 單則再判斷輸出解析
//
//	Scenario: 各 decision 的接受與拒絕
//	  Given 模型輸出與 allowResolved 旗標
//	  When 呼叫 ParseReevalOutput
//	  Then 回傳對應結果，或固定錯誤訊息
func Test_ParseReevalOutput(t *testing.T) {
	const updateBody = `"summary":"新摘要","facts":["f"],"questions":["q?"],"next_step":"下一步","reply_draft":null`
	tests := []struct {
		name          string
		raw           string
		allowResolved bool
		want          inbox.ReevalDecision
		wantErr       string
		errPrefix     bool
	}{
		{name: "resolved with operator reply", raw: `{"decision":"resolved"}`, allowResolved: true, want: inbox.ReevalResolved},
		{name: "resolved without operator reply", raw: `{"decision":"resolved"}`, wantErr: "只有對方 inbound、沒有運營者 outbound 時不得 resolved"},
		{name: "empty separate", raw: `{"decision":"separate","summary":"","facts":[],"questions":[],"next_step":"","reply_draft":null}`, allowResolved: true, want: inbox.ReevalSeparate},
		{name: "separate with only the decision", raw: `{"decision":"separate"}`, want: inbox.ReevalSeparate},
		{name: "separate with null fields", raw: `{"decision":"separate","summary":null,"facts":null,"questions":null,"next_step":"  ","reply_draft":null}`, want: inbox.ReevalSeparate},
		{
			name: "separate with summary", raw: `{"decision":"separate","summary":"另一件事","facts":[],"questions":[],"next_step":"","reply_draft":null}`, allowResolved: true,
			wantErr: "separate 的 summary、facts、questions、next_step 必須為空，reply_draft 必須為 null",
		},
		{name: "separate with facts", raw: `{"decision":"separate","facts":["x"]}`, wantErr: "separate 的 summary、facts、questions、next_step 必須為空，reply_draft 必須為 null"},
		{name: "separate with empty reply_draft", raw: `{"decision":"separate","reply_draft":""}`, wantErr: "separate 的 summary、facts、questions、next_step 必須為空，reply_draft 必須為 null"},
		{name: "separate with numeric summary", raw: `{"decision":"separate","summary":1}`, wantErr: "separate 的 summary、facts、questions、next_step 必須為空，reply_draft 必須為 null"},
		{name: "update", raw: `{"decision":"update",` + updateBody + `}`, want: inbox.ReevalUpdate},
		{name: "update in a fence", raw: "```json\n{\"decision\":\"update\"," + updateBody + "}\n```", want: inbox.ReevalUpdate},
		{name: "update without next_step", raw: `{"decision":"update","summary":"s","questions":["q"]}`, wantErr: "suggest 必須具備非空 next_step"},
		{name: "update with null summary", raw: `{"decision":"update","summary":null,"next_step":"n"}`, wantErr: "update 無法對應建議結果：", errPrefix: true},
		{name: "unknown decision", raw: `{"decision":"nope"}`, allowResolved: true, wantErr: "再判斷 decision 必須是 unchanged、update、resolved、todo、track 或 separate"},
		{name: "missing decision", raw: `{}`, wantErr: "再判斷 decision 必須是 unchanged、update、resolved、todo、track 或 separate"},
		{name: "non-string decision", raw: `{"decision":1}`, wantErr: "再判斷 decision 必須是 unchanged、update、resolved、todo、track 或 separate"},
		{name: "not an object", raw: `[]`, wantErr: "再判斷 decision 必須是 unchanged、update、resolved、todo、track 或 separate"},
		{name: "not json", raw: `oops`, wantErr: "無效的 JSON 輸出：", errPrefix: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := inbox.ParseReevalOutput(testCase.raw, levelFor(testCase.allowResolved))
			if testCase.wantErr != "" {
				if err == nil {
					t.Fatalf("error = nil, want %q", testCase.wantErr)
				}
				if testCase.errPrefix && !strings.HasPrefix(err.Error(), testCase.wantErr) || !testCase.errPrefix && err.Error() != testCase.wantErr {
					t.Fatalf("error = %q, want %q", err, testCase.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("error = %v", err)
			}
			if got.Decision != testCase.want {
				t.Fatalf("Decision = %q, want %q", got.Decision, testCase.want)
			}
			if (got.Update != nil) != (testCase.want == inbox.ReevalUpdate) {
				t.Fatalf("Update = %+v", got.Update)
			}
			if got.Update != nil && (got.Update.Decision != inbox.DecisionSuggest || got.Update.Summary != "新摘要") {
				t.Fatalf("Update = %+v, want a suggest with the new summary", got.Update)
			}
		})
	}
}

// Feature: 再判斷觸發紀錄
//
//	Scenario: 紀錄是否觸發單則再判斷
//	  Given 水位 500、話題 42 的建議
//	  When 呼叫 RecordTriggers
//	  Then 只有同話題、id 大於水位的 outbound，或（inboundTriggers 時）非空 inbound 觸發
func Test_AdviceBatch_RecordTriggers(t *testing.T) {
	batch := testBatch(20, 500)
	tests := []struct {
		name            string
		batch           inbox.AdviceBatch
		record          inbox.Record
		inboundTriggers bool
		want            bool
	}{
		{name: "outbound above watermark", batch: batch, record: testRecord(501, "42", inbox.Out, "好"), want: true},
		{name: "outbound at watermark", batch: batch, record: testRecord(500, "42", inbox.Out, "好"), want: false},
		{name: "outbound in another topic", batch: batch, record: testRecord(501, "43", inbox.Out, "好"), want: false},
		{name: "outbound in another chat", batch: batch, record: func() inbox.Record { r := testRecord(501, "42", inbox.Out, "好"); r.ChatID = -200; return r }(), want: false},
		{name: "inbound without inbound triggers", batch: batch, record: testRecord(501, "42", inbox.In, "追問"), want: false},
		{name: "inbound with inbound triggers", batch: batch, record: testRecord(501, "42", inbox.In, "追問"), inboundTriggers: true, want: true},
		{name: "blank inbound with inbound triggers", batch: batch, record: testRecord(501, "42", inbox.In, "  "), inboundTriggers: true, want: false},
		{name: "inbound at watermark", batch: batch, record: testRecord(500, "42", inbox.In, "追問"), inboundTriggers: true, want: false},
		{name: "no watermark", batch: func() inbox.AdviceBatch { b := batch; b.ReevalWatermark = nil; return b }(), record: testRecord(501, "42", inbox.Out, "好"), want: false},
		{name: "topic-less batch", batch: func() inbox.AdviceBatch { b := batch; b.SourceThreadKey = ""; return b }(), record: testRecord(501, "", inbox.Out, "好"), want: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := testCase.batch.RecordTriggers(testCase.record, testCase.inboundTriggers); got != testCase.want {
				t.Fatalf("RecordTriggers = %v, want %v", got, testCase.want)
			}
		})
	}
}

// Feature: 再判斷觸發紀錄
//
//	Scenario: 從紀錄清單挑出觸發紀錄與其 inbound 來源
//	  Given 水位 500，話題 42 有 outbound 與 inbound，另有其他話題的紀錄
//	  When 呼叫 TriggeringRecords 與 TriggeringInboundRefs
//	  Then 依原順序回傳；inbound 來源只含 inbound，話題鍵為 42
func Test_AdviceBatch_TriggeringRecords(t *testing.T) {
	batch := testBatch(20, 500)
	records := []inbox.Record{
		testRecord(600, "42", inbox.Out, "回覆"),
		testRecord(601, "42", inbox.In, "追問"),
		testRecord(602, "43", inbox.In, "別處"),
		testRecord(400, "42", inbox.In, "舊的"),
	}
	got := batch.TriggeringRecords(records, true)
	if len(got) != 2 || got[0].MessageID != 600 || got[1].MessageID != 601 {
		t.Fatalf("TriggeringRecords = %v", got)
	}
	if got[0] != &records[0] {
		t.Fatal("TriggeringRecords must point into the given slice")
	}
	if got := batch.TriggeringRecords(records, false); len(got) != 1 || got[0].MessageID != 600 {
		t.Fatalf("TriggeringRecords without inbound = %v", got)
	}
	refs := batch.TriggeringInboundRefs(records, true)
	if len(refs) != 1 || refs[0] != (inbox.SourceRef{ChatID: -100, ThreadKey: "42", MessageID: 601}) {
		t.Fatalf("TriggeringInboundRefs = %+v", refs)
	}
	if refs := batch.TriggeringInboundRefs(records, false); len(refs) != 0 {
		t.Fatalf("TriggeringInboundRefs without inbound = %+v", refs)
	}
}

// Feature: 再判斷排程時間
//
//	Scenario: 再判斷嘗試是否到期
//	  Given 現在為 2026-11-22 12:00:00 +08:00，次數與保留時間各種組合
//	  When 呼叫 ReevalAttemptDue 與 ReevalReservationExpired
//	  Then 次數達上限不到期；無保留或保留時間（秒精度）不晚於現在才到期
func Test_AdviceBatch_ReevalDue(t *testing.T) {
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, taipeiZone)
	tests := []struct {
		name        string
		attempts    int
		next        *time.Time
		wantDue     bool
		wantExpired bool
	}{
		{name: "no reservation", attempts: 0, next: nil, wantDue: true, wantExpired: false},
		{name: "attempts exhausted, no reservation", attempts: 3, next: nil, wantDue: false, wantExpired: false},
		{name: "attempts exhausted, expired reservation", attempts: 3, next: timePtr(now.Add(-time.Hour)), wantDue: false, wantExpired: true},
		{name: "reservation in the past", attempts: 1, next: timePtr(now.Add(-time.Second)), wantDue: true, wantExpired: true},
		{name: "reservation now", attempts: 2, next: timePtr(now), wantDue: true, wantExpired: true},
		{name: "reservation within the current second", attempts: 1, next: timePtr(now.Add(500 * time.Millisecond)), wantDue: true, wantExpired: true},
		{name: "reservation in the future", attempts: 1, next: timePtr(now.Add(time.Second)), wantDue: false, wantExpired: false},
		{name: "reservation in another zone", attempts: 1, next: timePtr(now.UTC().Add(-time.Minute)), wantDue: true, wantExpired: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			batch := testBatch(20, 500)
			batch.ReevalAttempts = testCase.attempts
			batch.ReevalNextAttemptAt = testCase.next
			if got := batch.ReevalAttemptDue(now); got != testCase.wantDue {
				t.Fatalf("ReevalAttemptDue = %v, want %v", got, testCase.wantDue)
			}
			if got := batch.ReevalReservationExpired(now); got != testCase.wantExpired {
				t.Fatalf("ReevalReservationExpired = %v, want %v", got, testCase.wantExpired)
			}
		})
	}
}

// Feature: 快照列方向
//
//	Scenario: 只看 "] from " 之後 128 字內的 (ID: N, inbound|outbound): 結構
//	  Given 各種列文字
//	  When 呼叫 SnapshotLineDirection 與 SnapshotLineIsInboundAnchor
//	  Then 回傳結構上的方向；內文裡的假標記不算
func Test_SnapshotLineDirection(t *testing.T) {
	tests := []struct {
		name    string
		line    string
		want    inbox.Direction
		wantOK  bool
		inbound bool
	}{
		{name: "inbound", line: "[2026-11-16T12:00:00+08:00] from 小美 (ID: 100, inbound): 內文", want: inbox.In, wantOK: true, inbound: true},
		{name: "outbound", line: "[d] from me (ID: 7, outbound): x", want: inbox.Out, wantOK: true},
		{name: "no bracket", line: "from 小美 (ID: 100, inbound): x"},
		{name: "no from marker", line: "[d] 小美 (ID: 100, inbound): x"},
		{name: "non-numeric id", line: "[d] from a (ID: abc, inbound): x"},
		{name: "missing colon", line: "[d] from a (ID: 1, inbound)"},
		{name: "unknown direction", line: "[d] from a (ID: 1, sideways): x"},
		{name: "first marker wins", line: "[d] from a (ID: 1, outbound): y (ID: 2, inbound): z", want: inbox.Out, wantOK: true},
		{name: "marker at 128 characters", line: "[d] from " + strings.Repeat("字", 128) + " (ID: 1, inbound): x", want: inbox.In, wantOK: true, inbound: true},
		{name: "marker beyond 128 characters", line: "[d] from " + strings.Repeat("字", 129) + " (ID: 1, inbound): x"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, ok := inbox.SnapshotLineDirection(testCase.line)
			if ok != testCase.wantOK || got != testCase.want {
				t.Fatalf("SnapshotLineDirection = (%q, %v), want (%q, %v)", got, ok, testCase.want, testCase.wantOK)
			}
			if got := inbox.SnapshotLineIsInboundAnchor(testCase.line); got != testCase.inbound {
				t.Fatalf("SnapshotLineIsInboundAnchor = %v, want %v", got, testCase.inbound)
			}
		})
	}
}

// Feature: 單則再判斷輸入
//
//	Scenario: 超長時保留儲存結果、錨點與觸發訊息
//	  Given 40 列舊 outbound 上下文、1 列 inbound 錨點與兩則 outbound 觸發訊息
//	  When 呼叫 BuildReevalInput
//	  Then 總長不超過 16000 字元，結果、錨點、觸發訊息都在
func Test_AdviceBatch_BuildReevalInput_KeepsResultAnchorsAndTriggers(t *testing.T) {
	var snapshot strings.Builder
	snapshot.WriteString("[2026-11-16T12:00:00+08:00] from 小美 (ID: 100, inbound): ANCHOR_LINE\n")
	for id := 200; id < 240; id++ {
		fmt.Fprintf(&snapshot, "[2026-11-16T12:01:00+08:00] from 小美 (ID: %d, outbound): %s\n", id, strings.Repeat("舊上下文", 200))
	}
	batch := testBatch(20, 239)
	batch.InputSnapshot = snapshot.String()
	batch.ResultJSON = strPtr(`{"decision":"suggest","summary":"STORED_RESULT_MARKER","facts":[],"questions":["q?"],"next_step":"n"}`)
	records := []inbox.Record{
		testRecord(600, "42", inbox.In, strings.Repeat("其他新訊息", 80)),
		testRecord(700, "42", inbox.Out, "TRIGGER_ONE"),
		testRecord(710, "42", inbox.Out, "TRIGGER_TWO"),
	}
	text := batch.BuildReevalInput(records, false)
	if count := utf8.RuneCountInString(text); count > inbox.MaxSerializedChars {
		t.Fatalf("length = %d", count)
	}
	for _, want := range []string{"Stored result:\n", "STORED_RESULT_MARKER", "(ID: 100, inbound)", "ANCHOR_LINE", "TRIGGER_ONE", "TRIGGER_TWO"} {
		if !strings.Contains(text, want) {
			t.Fatalf("input lacks %q", want)
		}
	}
}

// Feature: 單則再判斷輸入
//
//	Scenario: 併入目標的 inbound 追問算觸發訊息
//	  Given inboundTriggers 為真，水位 500，另有一則大量 outbound 的其他新訊息
//	  When 呼叫 BuildReevalInput
//	  Then 追問出現在 "Triggering operator replies:" 區段
func Test_AdviceBatch_BuildReevalInput_InboundTrigger(t *testing.T) {
	batch := testBatch(20, 500)
	records := []inbox.Record{
		testRecord(600, "42", inbox.Out, strings.Repeat("其他新訊息", 400)),
		testRecord(610, "42", inbox.In, "FOLLOW_UP_INBOUND"),
	}
	text := batch.BuildReevalInput(records, true)
	_, after, found := strings.Cut(text, "Triggering owner replies:\n")
	if !found {
		t.Fatalf("input lacks the trigger section: %s", text)
	}
	triggering, _, _ := strings.Cut(after, "Other newer records:\n")
	if !strings.Contains(triggering, "FOLLOW_UP_INBOUND") {
		t.Fatalf("trigger section = %q", triggering)
	}
}

// Feature: 單則再判斷輸入
//
//	Scenario: 區段格式與排序
//	  Given 水位 500，話題 42 的新舊紀錄與其他話題紀錄
//	  When 呼叫 BuildReevalInput（inboundTriggers 為假）
//	  Then 輸出依固定區段排列；其他新紀錄依日期與 id 排序，水位以下與其他話題的紀錄不出現
func Test_AdviceBatch_BuildReevalInput_Layout(t *testing.T) {
	batch := testBatch(20, 500)
	batch.InputSnapshot = "[d] from 小美 (ID: 100, inbound): ANCHOR\n\n[d] from me (ID: 101, outbound): CONTEXT\n"
	records := []inbox.Record{
		testRecord(520, "42", inbox.In, "SECOND"),
		testRecord(510, "42", inbox.In, "FIRST"),
		testRecord(530, "42", inbox.Out, "REPLY"),
		testRecord(540, "43", inbox.Out, "ELSEWHERE"),
		testRecord(450, "42", inbox.Out, "OLD"),
	}
	want := "Stored result:\n" + *batch.ResultJSON + "\n\nStored snapshot:\n" +
		"[d] from 小美 (ID: 100, inbound): ANCHOR\n[d] from me (ID: 101, outbound): CONTEXT\n" +
		"\nTriggering owner replies:\n" +
		"[2026-11-20T12:50:00+08:00] from me (ID: 530, outbound): REPLY\n" +
		"Other newer records:\n" +
		"[2026-11-20T12:30:00+08:00] from me (ID: 510, inbound): FIRST\n" +
		"[2026-11-20T12:40:00+08:00] from me (ID: 520, inbound): SECOND\n"
	if got := batch.BuildReevalInput(records, false); got != want {
		t.Fatalf("BuildReevalInput =\n%s\nwant\n%s", got, want)
	}
}

// Feature: 單則再判斷輸入
//
//	Scenario: 錨點列合計仍超過上限
//	  Given 5 列各 4000 字元的 inbound 錨點
//	  When 呼叫 BuildReevalInput
//	  Then 快照以 "[TRUNCATED]" 開頭，從尾端保留錨點文字，總長恰為 16000 字元
func Test_AdviceBatch_BuildReevalInput_TruncatesAnchors(t *testing.T) {
	var lines []string
	for id := 1; id <= 5; id++ {
		lines = append(lines, fmt.Sprintf("[d] from a (ID: %d, inbound): %s%s", id, strings.Repeat("字", 3960), fmt.Sprintf("END%d", id)))
	}
	batch := testBatch(20, 500)
	batch.InputSnapshot = strings.Join(lines, "\n")
	got := batch.BuildReevalInput(nil, false)
	if count := utf8.RuneCountInString(got); count != inbox.MaxSerializedChars {
		t.Fatalf("length = %d, want %d", count, inbox.MaxSerializedChars)
	}
	if !strings.Contains(got, "Stored snapshot:\n[TRUNCATED]\n") {
		t.Fatal("snapshot lacks the truncation marker")
	}
	if !strings.Contains(got, "END5") || strings.Contains(got, "(ID: 1, inbound)") {
		t.Fatal("truncation must keep the tail of the anchors")
	}
}

// Feature: 記錄列格式
//
//	Scenario: 單則紀錄轉成快照列
//	  Given 長短不同的文字與缺少寄件者的紀錄
//	  When 呼叫 FormatLine 與 BoundedLine
//	  Then 文字超過上限才截斷並標記；預算不足以容納列頭時不產生列
func Test_Record_Lines(t *testing.T) {
	record := testRecord(5, "", inbox.In, strings.Repeat("字", 1500))
	record.From = nil
	if got, want := record.FormatLine(1000), "[2026-11-20T12:05:00+08:00] from unknown (ID: 5, inbound): "+strings.Repeat("字", 1000)+" [TRUNCATED]"; got != want {
		t.Fatalf("FormatLine = %q", got)
	}
	if got, want := record.FormatLine(1500), "[2026-11-20T12:05:00+08:00] from unknown (ID: 5, inbound): "+strings.Repeat("字", 1500); got != want {
		t.Fatalf("FormatLine at the limit = %q", got)
	}
	longFrom := testRecord(6, "", inbox.Out, "x")
	longFrom.From = strPtr(strings.Repeat("名", 200))
	if got, want := longFrom.FormatLine(10), "[2026-11-20T12:06:00+08:00] from "+strings.Repeat("名", 128)+" (ID: 6, outbound): x"; got != want {
		t.Fatalf("FormatLine with a long sender = %q", got)
	}

	line, ok := record.BoundedLine(100000)
	if !ok || !strings.HasSuffix(line, strings.Repeat("字", 1000)+" [TRUNCATED]") {
		t.Fatalf("BoundedLine caps the text at 1000 characters, got %q", line)
	}
	overhead := utf8.RuneCountInString(record.FormatLine(0))
	if _, ok := record.BoundedLine(overhead); ok {
		t.Fatal("BoundedLine without text budget must produce nothing")
	}
	if _, ok := record.BoundedLine(overhead - 1); ok {
		t.Fatal("BoundedLine below the header size must produce nothing")
	}
	line, ok = record.BoundedLine(overhead + 3)
	if !ok || utf8.RuneCountInString(line) != overhead+3 {
		t.Fatalf("BoundedLine = (%q, %v), want a line of %d characters", line, ok, overhead+3)
	}
}

// Feature: 錨點快照
//
//	Scenario: 錨點依配額編成快照與來源
//	  Given 兩則錨點（一則無話題），或 20 則超長錨點
//	  When 呼叫 SnapshotFromAnchorRecords
//	  Then 列以換行連接並回傳來源與最大 id；超長時總長不超過 16000 且每則錨點的 id 都在
func Test_SnapshotFromAnchorRecords(t *testing.T) {
	t.Run("small anchors", func(t *testing.T) {
		first, second := testRecord(5, "", inbox.In, "一"), testRecord(9, "42", inbox.In, "二")
		snapshot, sources, maxID := inbox.SnapshotFromAnchorRecords([]*inbox.Record{&first, &second})
		want := first.FormatLine(1000) + "\n" + second.FormatLine(1000)
		if snapshot != want {
			t.Fatalf("snapshot = %q, want %q", snapshot, want)
		}
		wantSources := []inbox.SourceRef{{ChatID: -100, MessageID: 5}, {ChatID: -100, ThreadKey: "42", MessageID: 9}}
		if len(sources) != 2 || sources[0] != wantSources[0] || sources[1] != wantSources[1] || maxID != 9 {
			t.Fatalf("sources = %+v, maxID = %d", sources, maxID)
		}
	})
	t.Run("no anchors", func(t *testing.T) {
		snapshot, sources, maxID := inbox.SnapshotFromAnchorRecords(nil)
		if snapshot != "" || len(sources) != 0 || maxID != 0 {
			t.Fatalf("got (%q, %v, %d)", snapshot, sources, maxID)
		}
	})
	t.Run("unicode anchors fit the budget", func(t *testing.T) {
		records := make([]inbox.Record, 20)
		anchors := make([]*inbox.Record, 20)
		for index := range records {
			records[index] = testRecord(int64(index+1), "", inbox.In, strings.Repeat("內容🙂", 2000))
			records[index].From = strPtr(strings.Repeat("姓名🙂", 2000))
			anchors[index] = &records[index]
		}
		snapshot, sources, maxID := inbox.SnapshotFromAnchorRecords(anchors)
		if utf8.RuneCountInString(snapshot) > inbox.MaxSerializedChars || !strings.Contains(snapshot, "[TRUNCATED]") {
			t.Fatalf("snapshot of %d characters", utf8.RuneCountInString(snapshot))
		}
		if len(sources) != 20 || maxID != 20 {
			t.Fatalf("sources = %d, maxID = %d", len(sources), maxID)
		}
		for _, source := range sources {
			if !strings.Contains(snapshot, fmt.Sprintf("(ID: %d, inbound):", source.MessageID)) {
				t.Fatalf("snapshot lacks anchor %d", source.MessageID)
			}
		}
	})
}

// Feature: 紀錄文字判斷與話題比對
//
//	Scenario: 空白文字與話題鍵
//	  Given 無文字、空白文字、有文字的紀錄，與有無話題的建議
//	  When 呼叫 HasText 與 SameTopic
//	  Then 只有非空白文字算有文字；聊天與話題鍵都相同才同話題（無話題以空字串比對）
func Test_Record_HasText_And_SameTopic(t *testing.T) {
	if (inbox.Record{}).HasText() || testRecord(1, "", inbox.In, " \n").HasText() || !testRecord(1, "", inbox.In, "x").HasText() {
		t.Fatal("HasText mismatch")
	}
	batch := testBatch(20, 1)
	if !batch.SameTopic(testRecord(1, "42", inbox.In, "x")) || batch.SameTopic(testRecord(1, "", inbox.In, "x")) || batch.SameTopic(testRecord(1, "43", inbox.In, "x")) {
		t.Fatal("SameTopic mismatch for a topic batch")
	}
	batch.SourceThreadKey = ""
	if !batch.SameTopic(testRecord(1, "", inbox.In, "x")) || batch.SameTopic(testRecord(1, "42", inbox.In, "x")) {
		t.Fatal("SameTopic mismatch for a topic-less batch")
	}
}
