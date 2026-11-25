package userclient

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"telebrain/domain/userclient"

	"github.com/gotd/td/tg"
)

const privateUser = int64(998298415)

// finder is a userFinder that answers from users, fails with err, or waits for the context when hold is set; it counts calls.
type finder struct {
	mutex sync.Mutex
	users []*tg.User
	err   error
	hold  bool
	calls int
}

func (lookup *finder) find(ctx context.Context, _ []int64) ([]*tg.User, error) {
	lookup.mutex.Lock()
	lookup.calls++
	hold, users, err := lookup.hold, lookup.users, lookup.err
	lookup.mutex.Unlock()
	if hold {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return users, err
}

func (lookup *finder) count() int {
	lookup.mutex.Lock()
	defer lookup.mutex.Unlock()
	return lookup.calls
}

// privateMessage is a short update the way gotd converts it: a message of a private chat and no entities.
func privateMessage(userID int64) *tg.Message {
	return message(&tg.PeerUser{UserID: userID}, "你好", from(userID))
}

var xiaoMei = &tg.User{ID: privateUser, FirstName: "小美"}

func observed(t *testing.T, book *userBook, input *tg.Message, given tg.Entities, find userFinder) (title, sender *string) {
	t.Helper()
	completed := book.complete(t.Context(), given, input, operator.UserID, find)
	result, ok := observe(input, completed, operator)
	if !ok {
		t.Fatal("the message is not observed")
	}
	return result.ChatTitle, result.From
}

// Feature: 私聊名稱
//
//	Scenario: 短更新沒有附帶使用者資料時，聊天名稱與寄件人名稱用已知的名稱補上（go-inbox-private-chat-names: Private chat names do not depend on update entities）
//	  Given 名稱快取先前從更新附帶的使用者資料、更新批次、對話列表看過使用者 998298415 叫「小美」
//	  When 該使用者的私聊短更新（沒有任何 entities）轉成觀察訊息
//	  Then 聊天名稱與寄件人都是「小美」，沒有向連線查詢
func Test_UserBook_FillsAPrivateChatFromKnownUsers(t *testing.T) {
	sources := []struct {
		name     string
		remember func(*userBook)
	}{
		{"an earlier message update", func(book *userBook) {
			book.rememberEntities(tg.Entities{Users: map[int64]*tg.User{privateUser: xiaoMei}})
		}},
		{"an earlier update batch", func(book *userBook) {
			book.rememberBatch(&tg.Updates{Users: []tg.UserClass{xiaoMei}})
		}},
		{"an earlier combined batch", func(book *userBook) {
			book.rememberBatch(&tg.UpdatesCombined{Users: []tg.UserClass{xiaoMei}})
		}},
	}
	for _, source := range sources {
		t.Run(source.name, func(t *testing.T) {
			book, lookup := &userBook{}, &finder{}
			source.remember(book)

			title, sender := observed(t, book, privateMessage(privateUser), tg.Entities{}, lookup.find)

			if title == nil || *title != "小美" || sender == nil || *sender != "小美" || lookup.count() != 0 {
				t.Fatalf("title %v, sender %v, lookups %d", title, sender, lookup.count())
			}
		})
	}
}

// Feature: 私聊名稱
//
//	Scenario: 快取沒有時向既有連線查詢，查到的名稱記進快取；查不到、出錯或逾時都仍觀察到訊息、名稱為空，且一段時間內不重複查（go-inbox-private-chat-names: Private chat names do not depend on update entities）
//	  Given 查詢各種結果的使用者 998298415
//	  When 連續兩則沒有 entities 的私聊短更新
//	  Then 查到：兩則都有名稱、只查一次；查不到、出錯、逾時：兩則都被觀察、名稱為空、只查一次；逾時的那次在期限內返回
func Test_UserBook_LooksUpUnknownUsers(t *testing.T) {
	tests := []struct {
		name      string
		lookup    *finder
		wantName  string
		wantCalls int
	}{
		{name: "found", lookup: &finder{users: []*tg.User{xiaoMei}}, wantName: "小美", wantCalls: 1},
		{name: "nothing found", lookup: &finder{}, wantCalls: 1},
		{name: "the lookup fails", lookup: &finder{err: errors.New("CHANNEL_INVALID")}, wantCalls: 1},
		{name: "the lookup never answers", lookup: &finder{hold: true}, wantCalls: 1},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			book := &userBook{timeout: 30 * time.Millisecond}
			started := time.Now()

			firstTitle, firstSender := observed(t, book, privateMessage(privateUser), tg.Entities{}, testCase.lookup.find)
			secondTitle, secondSender := observed(t, book, privateMessage(privateUser), tg.Entities{}, testCase.lookup.find)

			got := func(value *string) string {
				if value == nil {
					return ""
				}
				return *value
			}
			if got(firstTitle) != testCase.wantName || got(firstSender) != testCase.wantName || got(secondTitle) != testCase.wantName || got(secondSender) != testCase.wantName {
				t.Fatalf("names %v %v %v %v, want %q", firstTitle, firstSender, secondTitle, secondSender, testCase.wantName)
			}
			if testCase.lookup.count() != testCase.wantCalls || time.Since(started) > 3*time.Second {
				t.Fatalf("lookups %d after %v", testCase.lookup.count(), time.Since(started))
			}
		})
	}
}

// Feature: 私聊名稱
//
//	Scenario: 更新已附帶使用者、或不是私聊時不查詢，行為不變（go-inbox-private-chat-names: Private chat names do not depend on update entities）
//	  Given 附帶使用者資料的私聊更新、群組與頻道的訊息
//	  When 補名稱
//	  Then 都不呼叫查詢；附帶的名稱照用，群組與頻道的聊天名稱與寄件人與原本相同
func Test_UserBook_LeavesCompleteAndGroupUpdatesAlone(t *testing.T) {
	lookup := &finder{users: []*tg.User{xiaoMei}}
	book := &userBook{}

	withEntities, _ := observed(t, book, message(&tg.PeerUser{UserID: 777}, "hi", from(777)), entities, lookup.find)
	groupTitle, groupSender := observed(t, book, message(&tg.PeerChat{ChatID: 500}, "收到", from(777)), entities, lookup.find)
	channelTitle, _ := observed(t, book, message(&tg.PeerChannel{ChannelID: 777}, "好", from(777)), entities, lookup.find)
	unknownGroupTitle, _ := observed(t, book, message(&tg.PeerChat{ChatID: 501}, "?", from(999)), tg.Entities{}, lookup.find)

	if withEntities == nil || *withEntities != "Bob Chen" || groupTitle == nil || *groupTitle != "舊式群組" || groupSender == nil || *groupSender != "Bob Chen" ||
		channelTitle == nil || *channelTitle != "工作群" || unknownGroupTitle != nil || lookup.count() != 0 {
		t.Fatalf("titles %v %v %v %v, lookups %d", withEntities, groupTitle, channelTitle, unknownGroupTitle, lookup.count())
	}
}

// Feature: 私聊名稱
//
//	Scenario: 來源把收到的私聊短更新交給接收迴圈時，名稱已補上（go-inbox-private-chat-names: Private chat names do not depend on update entities）
//	  Given 一個已看過使用者「小美」的來源，操作者已知
//	  When 來源收到該使用者沒有 entities 的私聊更新
//	  Then 交給接收迴圈的觀察訊息有聊天名稱與寄件人「小美」
func Test_Source_Deliver_NamesAPrivateChatFromWhatItHasSeen(t *testing.T) {
	opened := &source{items: make(chan userclient.Item, 1)}
	opened.operator.Store(&operator)
	opened.users.remember(xiaoMei)

	opened.deliver(t.Context(), tg.Entities{}, privateMessage(privateUser))

	item := <-opened.items
	if item.Message == nil || item.Message.ChatTitle == nil || *item.Message.ChatTitle != "小美" || item.Message.From == nil || *item.Message.From != "小美" {
		t.Fatalf("item %+v", item.Message)
	}
}
