package inbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"telebrain/application/inbox/command"
	domain "telebrain/domain/inbox"
	"telebrain/services/telegram"
)

// Texts of the answers to a press of an advice button.
const (
	answerNotRunning   = "收件匣未在執行中"
	answerStaleNotice  = "這個按鈕已失效"
	answerAdding       = "正在加入，請稍候"
	answerInvalidState = "狀態不符"
	answerNoSource     = "沒有可加入的來源訊息"
	answerNoAdvice     = "找不到建議"
	answerNoMessage    = "找不到來源訊息"
	answerNotAdded     = "尚未加入待辦"
	adviceDataPrefix   = "advice:"
)

// AdviceAcceptor adds the source of an advice to the todos.
type AdviceAcceptor interface {
	Handle(ctx context.Context, id int64) (command.AdviceAccepted, error)
}

// AdviceReader reads an advice; domain.ErrAdviceNotFound when there is none.
type AdviceReader interface {
	Get(ctx context.Context, id int64) (domain.AdviceBatch, error)
}

// adviceKeyboardOf is the button under the notice of an advice: add to the todos, or the todo it became; none when clear.
func adviceKeyboardOf(id int64, todoRef *string, clear bool) telegram.InlineKeyboardMarkup {
	if clear {
		return telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{}}
	}
	button := telegram.InlineKeyboardButton{Text: "加入待辦", CallbackData: fmt.Sprintf("advice:add:%d", id)}
	if todoRef != nil {
		button = telegram.InlineKeyboardButton{Text: "已加入待辦 " + displayReference(*todoRef), CallbackData: fmt.Sprintf("advice:done:%d", id)}
	}
	return telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{{button}}}
}

// adviceReply is the answer to a press of an advice button; Keyboard nil leaves the keyboard, an empty one removes it.
type adviceReply struct {
	text     string
	alert    bool
	keyboard *telegram.InlineKeyboardMarkup
}

func replaceKeyboard(keyboard telegram.InlineKeyboardMarkup) *telegram.InlineKeyboardMarkup {
	return &keyboard
}

// parseAdviceData reads advice:add:<id> and advice:done:<id>.
func parseAdviceData(data string) (action string, id int64, ok bool) {
	rest, isAdvice := strings.CutPrefix(data, adviceDataPrefix)
	if !isAdvice {
		return "", 0, false
	}
	action, text, found := strings.Cut(rest, ":")
	parsed, err := strconv.ParseInt(text, 10, 64)
	if !found || err != nil || (action != "add" && action != "done") {
		return "", 0, false
	}
	return action, parsed, true
}

// handleAdvice answers a press of the button under an advice notice. The press must come from the notice of that advice.
func (buttons *Buttons) handleAdvice(ctx context.Context, bot BotAnswerer, query telegram.CallbackQuery, action string, id int64) {
	reply := buttons.adviceReply(ctx, query, action, id)
	answer(ctx, bot, query.ID, reply.text, reply.alert)
	if reply.keyboard == nil {
		return
	}
	if err := bot.EditReplyMarkup(ctx, query.Message.Chat.ID, query.Message.MessageID, *reply.keyboard); err != nil {
		slog.WarnContext(ctx, "could not update the advice keyboard", "advice", id, "error", err)
	}
}

func (buttons *Buttons) adviceReply(ctx context.Context, query telegram.CallbackQuery, action string, id int64) adviceReply {
	if buttons.Advice == nil || buttons.AdviceAccept == nil {
		return adviceReply{text: answerNotRunning}
	}
	batch, err := buttons.Advice.Get(ctx, id)
	if err != nil && !errors.Is(err, domain.ErrAdviceNotFound) {
		return adviceFailure(ctx, id, err)
	}
	if err != nil || batch.HomeChatID != query.Message.Chat.ID || batch.SentMessageID == nil || *batch.SentMessageID != query.Message.MessageID {
		return adviceReply{text: answerStaleNotice}
	}
	if action == "done" {
		return adviceStatus(batch)
	}
	accepted, err := buttons.AdviceAccept.Handle(ctx, id)
	if err != nil {
		return adviceFailure(ctx, id, err)
	}
	return adviceAcceptReply(ctx, id, accepted)
}

// adviceStatus is the answer to the status button: the todo of the advice, or what is missing.
func adviceStatus(batch domain.AdviceBatch) adviceReply {
	switch {
	case !batch.Open():
		return adviceAcceptReply(context.Background(), batch.ID, command.AdviceAccepted{Outcome: command.AdviceInvalidState})
	case batch.HasTodo():
		return adviceAcceptReply(context.Background(), batch.ID, command.AdviceAccepted{Outcome: command.AdviceAlreadyAdded, Ref: domain.TodoLabel(batch.TodoIDs)})
	default:
		return adviceReply{text: answerNotAdded, keyboard: replaceKeyboard(adviceKeyboardOf(batch.ID, nil, false))}
	}
}

func adviceAcceptReply(ctx context.Context, id int64, accepted command.AdviceAccepted) adviceReply {
	cleared := replaceKeyboard(adviceKeyboardOf(id, nil, true))
	switch accepted.Outcome {
	case command.AdviceAdded, command.AdviceAlreadyAdded:
		reference := accepted.Ref
		return adviceReply{text: "已加入待辦 " + displayReference(reference), keyboard: replaceKeyboard(adviceKeyboardOf(id, &reference, false))}
	case command.AdviceProcessing:
		return adviceReply{text: answerAdding}
	case command.AdviceInvalidState:
		return adviceReply{text: answerInvalidState, keyboard: cleared}
	case command.AdviceNoSource:
		return adviceReply{text: answerNoSource, keyboard: cleared}
	case command.AdviceNotFound:
		return adviceReply{text: answerNoAdvice, keyboard: cleared}
	case command.AdviceSourceMissing:
		return adviceReply{text: answerNoMessage, keyboard: cleared}
	default:
		return adviceFailure(ctx, id, errors.New(accepted.Reason))
	}
}

// adviceFailure answers a press that failed with a pop-up that does not carry the reason; the reason is logged.
func adviceFailure(ctx context.Context, id int64, cause error) adviceReply {
	slog.ErrorContext(ctx, "advice button action failed", "advice", id, "error", cause)
	return adviceReply{text: answerFailed, alert: true}
}
