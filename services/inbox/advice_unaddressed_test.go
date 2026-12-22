package inbox_test

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	domain "telebrain/domain/inbox"
)

// groupRecord is a group message of bob in thread (nil for none) dated minutesAgo before now, addressed as to says.
func groupRecord(now time.Time, id int64, thread *string, minutesAgo int, text string, to *domain.ToOwner) domain.Record {
	date := now.Add(-time.Duration(minutesAgo) * time.Minute).Format(time.RFC3339)
	return domain.Record{MessageID: id, ChatID: adviceChatID, ThreadID: thread, Direction: domain.In, From: str("bob"), FromID: 42, Date: date,
		ChatTitle: str("工作群"), Text: str(text), Group: true, ToOwner: to}
}

// captureGroup stores a group message of bob in thread (nil for none), addressed as to says.
func (fixture *adviceFixture) captureGroup(t *testing.T, id int64, thread *string, minutesAgo int, text string, to *domain.ToOwner) {
	t.Helper()
	if _, err := fixture.store.Append(groupRecord(fixture.now, id, thread, minutesAgo, text, to)); err != nil {
		t.Fatal(err)
	}
}

func (fixture *adviceFixture) assigned(t *testing.T, thread string) []int64 {
	t.Helper()
	ids, err := fixture.repository.AssignedMessageIDs(t.Context(), adviceChatID, thread)
	if err != nil {
		t.Fatal(err)
	}
	return slices.Sorted(maps.Keys(ids))
}

var mentioned = &domain.ToOwner{Kind: domain.AddressedByMention}

// Feature: 沒點名擁有者的群組訊息不出建議
//
//	Scenario: 沒點名的群組訊息不分析、不成為建議；點名的訊息照舊，沒點名的只當上下文
//	  Given 一則沒點名的訊息 801；另一輪有沒點名的 700（別人寫的）和 @ 擁有者的 701
//	  When tick
//	  Then 只有 801 時沒有分析、沒有批次；第二輪批次只擁有 701，快照裡看得到 700
//
// spectra-scenario: inbox-proactive-advice / Unaddressed chatter is context only
func Test_Advice_UnaddressedGroupMessagesAreContextOnly(t *testing.T) {
	alone := newAdviceFixture(t)
	alone.captureGroup(t, 801, nil, 30, "明天 demo 改成下午三點", nil)
	alone.tick(t)
	aloneAnalyzed, _, _ := alone.script.counts()

	fixture := newAdviceFixture(t)
	other := groupRecord(fixture.now, 700, nil, 40, "週五聚餐訂好了", nil)
	other.From, other.FromID = str("amy"), 7
	if _, err := fixture.store.Append(other); err != nil {
		t.Fatal(err)
	}
	fixture.captureGroup(t, 701, nil, 30, "@power 請確認名單", mentioned)
	fixture.tick(t)
	analyzed, _, _ := fixture.script.counts()

	if aloneAnalyzed != 0 || len(alone.active(t)) != 0 {
		t.Fatalf("unaddressed alone: analyzed %d, active %d", aloneAnalyzed, len(alone.active(t)))
	}
	if analyzed != 1 || !slices.Equal(fixture.assigned(t, ""), []int64{701}) || !strings.Contains(fixture.script.prompts[0], "(ID: 700, inbound): 週五聚餐訂好了") {
		t.Fatalf("analyzed %d, assigned %v, prompt %q", analyzed, fixture.assigned(t, ""), fixture.script.prompts)
	}
}

// Feature: 沒點名擁有者的群組訊息不出建議
//
//	Scenario: 先傳內容、下面才單獨 @ 擁有者時，同一個人 10 分鐘內在前面寫的最多 5 則一起當點名的內容；@ 回覆的那則也算
//	  Given bob 先寫 6 則（20、9、8、7、6、5 分鐘前），amy 在中間寫一則，bob 4 分鐘前單獨 @ 擁有者；另一輪 bob 回覆 amy 一小時前的訊息並 @ 擁有者
//	  When tick
//	  Then 批次擁有 bob 10 分鐘內最新的 5 則與 @ 那則，不含 20 分鐘前那則與 amy 的；快照把那 5 則標成（同一人接著點名你）；回覆的那則也被擁有
//
// spectra-scenario: inbox-proactive-advice / Message before a bare mention is taken in
func Test_Advice_AMentionTakesInWhatItsSenderWroteJustBefore(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.captureGroup(t, 900, nil, 20, "很久以前的事", nil)
	for index, minutes := range []int{9, 8, 7, 6, 5} {
		fixture.captureGroup(t, int64(901+index), nil, minutes, "報價單第 "+string(rune('1'+index))+" 點要改", nil)
	}
	amy := groupRecord(fixture.now, 906, nil, 5, "我先去開會", nil)
	amy.From, amy.FromID = str("amy"), 7
	if _, err := fixture.store.Append(amy); err != nil {
		t.Fatal(err)
	}
	fixture.captureGroup(t, 907, nil, 4, "@power", mentioned)

	replied := newAdviceFixture(t)
	question := groupRecord(replied.now, 500, nil, 60, "這個 API 下週能上嗎", nil)
	question.From, question.FromID = str("amy"), 7
	if _, err := replied.store.Append(question); err != nil {
		t.Fatal(err)
	}
	reply := groupRecord(replied.now, 501, nil, 10, "@power 這要你決定", mentioned)
	reply.ReplyTo = new(int64)
	*reply.ReplyTo = 500
	if _, err := replied.store.Append(reply); err != nil {
		t.Fatal(err)
	}

	fixture.tick(t)
	replied.tick(t)

	if got := fixture.assigned(t, ""); !slices.Equal(got, []int64{901, 902, 903, 904, 905, 907}) {
		t.Fatalf("assigned %v", got)
	}
	if prompt := fixture.script.prompts[0]; !strings.Contains(prompt, "(ID: 901, inbound)（同一人接著點名你）: ") || strings.Contains(prompt, "(ID: 906, inbound)（") {
		t.Fatalf("prompt %q", prompt)
	}
	if got := replied.assigned(t, ""); !slices.Equal(got, []int64{500, 501}) {
		t.Fatalf("reply: assigned %v", got)
	}
}

// Feature: 沒點名擁有者的群組訊息不出建議
//
//	Scenario: 已送出的建議所在話題，沒點名的閒聊不觸發群組重新評估
//	  Given 話題有一則剛送出的建議，之後來了一則沒點名的閒聊
//	  When tick
//	  Then 沒有群組重新評估，也沒有單則重新評估
func Test_Advice_ChatterDoesNotWakeTheTopicGroup(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.delivered(t)
	other := groupRecord(fixture.now, 600, nil, 5, "哈哈", nil)
	other.From, other.FromID = str("amy"), 7
	if _, err := fixture.store.Append(other); err != nil {
		t.Fatal(err)
	}

	fixture.tick(t)

	_, grouped, singled := fixture.script.counts()
	if grouped != 0 || singled != 0 {
		t.Fatalf("grouped %d, singled %d", grouped, singled)
	}
}
