package mcp

import (
	"context"
	"testing"

	"telebrain/domain/relay"
	"telebrain/domain/schedule"
)

type coworkerTargets []int64

func (targets coworkerTargets) Handle(context.Context) (schedule.Settings, error) {
	return schedule.Settings{CoworkerChats: targets}, nil
}

// Feature: 同事群組不能當目標
//
//	Scenario: 非同事 session 的 send_message、send_file 指向同事群組時回錯誤、不排入
//	  Given -300 是同事群組
//	  When 兩個工具指向 -300，send_message 再指向 1001
//	  Then -300 的兩次回「同事群組不能當排程或通知的目標」且 relay 沒有東西，1001 照常排入
func Test_SendTools_RefuseCoworkerGroups(t *testing.T) {
	queue := relay.New()
	messages := NewMessageTools(queue).Refusing(coworkerTargets{-300})
	files := NewGeneralTools(nil, nil, queue, nil).Refusing(coworkerTargets{-300})

	refused := messages.Send(t.Context(), SendMessageArguments{ChatID: "-300", Text: "hi"})
	file := files.SendFile(t.Context(), SendFileArguments{ChatID: "-300", Path: "x"})
	allowed := messages.Send(t.Context(), SendMessageArguments{ChatID: "1001", Text: "hi"})

	_, queued := queue.Pop("-300", nil)
	_, sent := queue.Pop("1001", nil)
	if refused != "錯誤："+schedule.CoworkerTarget || file != refused || allowed != "已排入回覆。" || queued || !sent {
		t.Fatalf("refused %q file %q allowed %q queued %v sent %v", refused, file, allowed, queued, sent)
	}
}
