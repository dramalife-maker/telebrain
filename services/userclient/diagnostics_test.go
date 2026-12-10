package userclient

import (
	"bytes"
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"telebrain/domain/userclient"

	"github.com/gotd/td/tg"
)

// Feature: 使用者帳號收訊：診斷欄位
//
//	Scenario: 觀測的訊息記下文字有沒有「@」與 entity 種類（go-user-client: Long-lived receive produces observed messages）
//	  Given 帶 @ 文字與 mention、url、mention name entity 的 topic 訊息，以及沒有 @ 的訊息
//	  When 映射
//	  Then 前者 HasAt 為 true、EntityKinds 依出現順序且不重複；後者 false 且沒有種類
func Test_Observe_KeepsTheAtSignAndEntityKinds(t *testing.T) {
	group := &tg.PeerChannel{ChannelID: 777}
	with := &tg.Message{ID: 1, PeerID: group, Message: "@alice 看 https://x.test"}
	with.SetEntities([]tg.MessageEntityClass{
		&tg.MessageEntityMention{Offset: 0, Length: 6}, &tg.MessageEntityURL{Offset: 9, Length: 14},
		&tg.MessageEntityMention{Offset: 0, Length: 6}, &tg.MessageEntityMentionName{UserID: 42},
	})

	got, ok := observe(with, entities, operator)
	plain, plainOK := observe(&tg.Message{ID: 2, PeerID: group, Message: "大家看"}, entities, operator)

	if !ok || !got.HasAt || !slices.Equal(got.EntityKinds, []string{"mention", "url", "mention_name"}) {
		t.Fatalf("observed = %+v (%v)", got, ok)
	}
	if !plainOK || plain.HasAt || plain.EntityKinds != nil {
		t.Fatalf("plain = %+v (%v)", plain, plainOK)
	}
}

// Feature: 使用者帳號收訊：診斷欄位
//
//	Scenario: 別人編輯後提到擁有者的訊息記一行，不含內容與名稱；自己的、與擁有者無關的編輯不記（go-user-client: Long-lived receive produces observed messages）
//	  Given 擁有者 alice
//	  When 收到加上 @alice 的編輯、被標記的編輯、沒有 @ 的編輯、自己的 @alice 編輯
//	  Then 只有前兩則各記一行，含 chat_id、message_id、names_operator、mentioned、has_at、entity_kinds
func Test_LogEdit_RecordsOnlyEditsThatMayAddressTheOperator(t *testing.T) {
	var buffer bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buffer, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	opened := &source{}
	opened.operator.Store(&userclient.Operator{UserID: 42, Username: text("alice")})
	group := &tg.PeerChannel{ChannelID: 777}
	named := &tg.Message{ID: 5, PeerID: group, Message: "機密 @Alice"}
	named.SetEntities([]tg.MessageEntityClass{&tg.MessageEntityMention{Offset: 3, Length: 6}})

	for _, message := range []*tg.Message{
		named,
		{ID: 6, PeerID: group, Message: "機密", Mentioned: true},
		{ID: 7, PeerID: group, Message: "機密"},
		{ID: 8, PeerID: group, Message: "@alice", Out: true},
	} {
		opened.logEdit(context.Background(), message)
	}

	lines := strings.Split(strings.TrimSpace(buffer.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("log:\n%s", buffer.String())
	}
	for _, want := range []string{"observed an edit", "chat_id=-1000000000777", "message_id=5", "names_operator=true", "mentioned=false", "has_at=true", "entity_kinds=mention"} {
		if !strings.Contains(lines[0], want) {
			t.Errorf("first line lacks %s: %s", want, lines[0])
		}
	}
	if !strings.Contains(lines[1], "message_id=6") || !strings.Contains(lines[1], "mentioned=true") || !strings.Contains(lines[1], "names_operator=false") {
		t.Errorf("second line: %s", lines[1])
	}
	if strings.Contains(buffer.String(), "機密") || strings.Contains(strings.ToLower(buffer.String()), "alice") {
		t.Errorf("the log carries text or a name:\n%s", buffer.String())
	}
}
