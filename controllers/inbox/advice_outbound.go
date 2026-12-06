package inbox

import (
	"fmt"
	"strconv"
	"strings"

	"telebrain/application/inbox/command"
	domain "telebrain/domain/inbox"
)

// OutboundResponse is a message sent from the owner's account for an advice. Error is the reason of a failed send in words;
// the stored code never reaches the page.
type OutboundResponse struct {
	ID          int64   `json:"id"`
	Origin      string  `json:"origin"`
	OriginKind  string  `json:"origin_kind"`
	Text        string  `json:"text"`
	Status      string  `json:"status"`
	Error       *string `json:"error"`
	Destination string  `json:"destination"`
	CreatedAt   string  `json:"created_at"`
}

// SendTargetResponse is where the next send of an advice would go.
type SendTargetResponse struct {
	ChatID      int64   `json:"chat_id"`
	ChatTitle   string  `json:"chat_title"`
	ThreadTitle *string `json:"thread_title"`
	ReplyToText *string `json:"reply_to_text"`
}

func outboundResponses(thread command.AdviceThread) []OutboundResponse {
	responses := make([]OutboundResponse, 0, len(thread.Outbound))
	for _, record := range thread.Outbound {
		responses = append(responses, OutboundResponse{
			ID: record.ID, Origin: record.Origin, OriginKind: record.Kind, Text: record.Text, Status: record.Status,
			Error: failureText(record), Destination: thread.Destination, CreatedAt: utcText(record.CreatedAt),
		})
	}
	return responses
}

func sendTargetResponse(target *command.AdviceSendTarget) *SendTargetResponse {
	if target == nil {
		return nil
	}
	return &SendTargetResponse{ChatID: target.ChatID, ChatTitle: target.ChatTitle, ThreadTitle: target.ThreadTitle, ReplyToText: target.ReplyToText}
}

// failureText is the reason a send did not go out; nil for a send that did not fail.
func failureText(record domain.OutboundRecord) *string {
	if record.Status != domain.OutboundFailed && record.Status != domain.OutboundRejected {
		return nil
	}
	reason := "送出失敗"
	if record.Error != nil {
		code := *record.Error
		if seconds, found := strings.CutPrefix(code, domain.OutboundCodeFloodWait); found {
			if count, err := strconv.Atoi(seconds); err == nil {
				reason = fmt.Sprintf(textFloodWaitFmt, count)
			}
		}
		switch code {
		case domain.OutboundCodePeerFlood:
			reason = textPeerFlood
		case domain.OutboundCodeNotConnected:
			reason = textNotConnected
		case domain.OutboundCodeStale:
			reason = "送出沒有完成"
		default:
			if words, found := autoQuestionReasons[code]; found {
				reason = words
			}
		}
	}
	return &reason
}

// autoQuestionReasons say in words why an automatic question was not sent.
var autoQuestionReasons = map[string]string{
	domain.AutoQuestionDigits:   "問題含數字",
	domain.AutoQuestionChars:    "問題含不允許的字元",
	domain.AutoQuestionNumerals: "問題含連續的中文數字",
	domain.AutoQuestionMarks:    "問題的問號數量或位置不對",
	domain.AutoQuestionLength:   "問題長度不合",
	domain.AutoQuestionNewline:  "問題含換行",
	"rewrite_failed":            "助理沒能產生問題",
	"paused":                    "自動詢問已暫停",
}
