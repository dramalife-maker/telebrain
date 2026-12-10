package userclient

import (
	"strings"
	"testing"

	"github.com/gotd/td/tg"
)

// richOf is a message of someone else that holds only a rich message of blocks.
func richOf(blocks ...tg.PageBlockClass) *tg.Message {
	built := &tg.Message{ID: 10, PeerID: &tg.PeerChannel{ChannelID: 777}}
	built.SetRichMessage(tg.RichMessage{Blocks: blocks})
	return built
}

func plain(text string) tg.RichTextClass { return &tg.TextPlain{Text: text} }

func paragraph(texts ...tg.RichTextClass) tg.PageBlockClass {
	return &tg.PageBlockParagraph{Text: &tg.TextConcat{Texts: texts}}
}

// Feature: 使用者帳號收訊：新版排版格式
//
//	Scenario: 只有 rich message 的訊息讀得到文字，段落、標題、清單、引用、表格、摺疊與巢狀的文字格式都抽出來（go-user-client: Long-lived receive produces observed messages）
//	  Given 一則沒有 message 文字、blocks 裡有 @alice 的群組訊息
//	  When 映射
//	  Then Text 是各區塊的文字（每區塊一行），MentionsOperator 為 true、HasAt 為 true、Rich 為 true
func Test_Observe_ReadsTheTextOfARichMessage(t *testing.T) {
	message := richOf(
		&tg.PageBlockHeading2{Text: plain("週報")},
		paragraph(plain("請 "), &tg.TextBold{Text: &tg.TextItalic{Text: &tg.TextMention{Text: plain("@alice")}}}, plain(" 看")),
		&tg.PageBlockList{Items: []tg.PageListItemClass{
			&tg.PageListItemText{Text: plain("第一項")},
			&tg.PageListItemBlocks{Blocks: []tg.PageBlockClass{paragraph(plain("第二項"))}},
		}},
		&tg.PageBlockOrderedList{Items: []tg.PageListOrderedItemClass{&tg.PageListOrderedItemText{Text: plain("步驟一")}}},
		&tg.PageBlockBlockquoteBlocks{Blocks: []tg.PageBlockClass{paragraph(plain("引文"))}, Caption: plain("出處")},
		&tg.PageBlockTable{Title: plain("表題"), Rows: []tg.PageTableRow{{Cells: []tg.PageTableCell{{Text: plain("甲")}, {Text: plain("乙")}}}}},
		&tg.PageBlockDetails{Title: plain("詳情"), Blocks: []tg.PageBlockClass{paragraph(&tg.TextURL{Text: plain("連結文字")})}},
		&tg.PageBlockPhoto{Caption: tg.PageCaption{Text: plain("圖說"), Credit: plain("來源")}},
		&tg.PageBlockPreformatted{Text: &tg.TextFixed{Text: plain("code")}},
		&tg.PageBlockDivider{},
		&tg.PageBlockUnsupported{},
	)

	got, ok := observe(message, entities, operator)

	if !ok || got.Text == nil || !got.MentionsOperator || !got.HasAt || !got.Rich {
		t.Fatalf("observed = %+v (%v)", got, ok)
	}
	want := "週報\n請 @alice 看\n第一項\n第二項\n步驟一\n引文\n出處\n表題\n甲\t乙\n詳情\n連結文字\n圖說\n來源\ncode"
	if *got.Text != want {
		t.Fatalf("text = %q, want %q", *got.Text, want)
	}
}

// Feature: 使用者帳號收訊：新版排版格式
//
//	Scenario: rich message 裡指向擁有者的提及型別也算提到（go-user-client: Long-lived receive produces observed messages）
//	  Given 文字沒有 @、但有指向擁有者 user id 的 TextMentionName；另一則指向別人
//	  When 映射
//	  Then 前者 MentionsOperator 為 true，後者 false
func Test_Observe_ReadsARichMentionOfTheOperator(t *testing.T) {
	own := richOf(paragraph(&tg.TextMentionName{UserID: 42, Text: plain("老闆")}, plain(" 看一下")))
	other := richOf(paragraph(&tg.TextMentionName{UserID: 888, Text: plain("別人")}))

	mine, mineOK := observe(own, entities, operator)
	theirs, theirsOK := observe(other, entities, operator)

	if !mineOK || !mine.MentionsOperator || !theirsOK || theirs.MentionsOperator {
		t.Fatalf("mine %+v (%v), theirs %+v (%v)", mine, mineOK, theirs, theirsOK)
	}
}

// Feature: 使用者帳號收訊：新版排版格式
//
//	Scenario: message 有文字時以它為準，不被 rich message 覆蓋；rich 裡的提及仍然算（go-user-client: Long-lived receive produces observed messages）
//	  Given message 為「原文」、rich 為「@alice」的訊息
//	  When 映射
//	  Then Text 是「原文」，MentionsOperator 為 true
func Test_Observe_KeepsTheMessageTextOverTheRichOne(t *testing.T) {
	built := richOf(paragraph(plain("@alice")))
	built.Message = "原文"

	got, ok := observe(built, entities, operator)

	if !ok || got.Text == nil || *got.Text != "原文" || !got.MentionsOperator {
		t.Fatalf("observed = %+v (%v)", got, ok)
	}
}

// Feature: 使用者帳號收訊：新版排版格式
//
//	Scenario: 沒有 rich message 的訊息不標 Rich；很深的巢狀不會讓抽字失控（go-user-client: Long-lived receive produces observed messages）
//	  Given 一般訊息與一千層巢狀粗體的 rich message
//	  When 映射
//	  Then 一般訊息 Rich 為 false；深層的映射完成
func Test_Observe_PlainAndDeeplyNested(t *testing.T) {
	nested := plain("深")
	for range 1000 {
		nested = &tg.TextBold{Text: nested}
	}
	deep, deepOK := observe(richOf(&tg.PageBlockParagraph{Text: nested}, paragraph(plain("淺"))), entities, operator)
	ordinary, ordinaryOK := observe(&tg.Message{ID: 1, PeerID: &tg.PeerChat{ChatID: 5}, Message: "hi"}, entities, operator)

	if !deepOK || deep.Text == nil || !strings.Contains(*deep.Text, "淺") || !ordinaryOK || ordinary.Rich {
		t.Fatalf("deep %+v (%v), ordinary %+v (%v)", deep, deepOK, ordinary, ordinaryOK)
	}
}
