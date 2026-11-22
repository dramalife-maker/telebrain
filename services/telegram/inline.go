package telegram

import (
	"context"
	"strings"
)

// InlineKeyboardButton is a button of a message that answers with CallbackData.
type InlineKeyboardButton struct {
	Text         string `json:"text"`
	CallbackData string `json:"callback_data,omitempty"`
}

// InlineKeyboardMarkup is the buttons under a message, row by row.
type InlineKeyboardMarkup struct {
	InlineKeyboard [][]InlineKeyboardButton `json:"inline_keyboard"`
}

// CallbackQuery is a press of an inline button: its data, who pressed it and the message that carries the keyboard.
type CallbackQuery struct {
	ID      string   `json:"id"`
	From    User     `json:"from"`
	Message *Message `json:"message"`
	Data    string   `json:"data"`
}

// SendInlineKeyboard sends text with a keyboard under it and returns the message id; a nil threadID targets the General
// topic.
func (client *Client) SendInlineKeyboard(ctx context.Context, chatID int64, threadID *int64, text string, keyboard InlineKeyboardMarkup) (int64, error) {
	type request struct {
		ChatID      int64                `json:"chat_id"`
		Text        string               `json:"text"`
		ThreadID    *int64               `json:"message_thread_id,omitempty"`
		ReplyMarkup InlineKeyboardMarkup `json:"reply_markup"`
	}
	var sent sentMessage
	if err := client.call(ctx, "sendMessage", request{ChatID: chatID, Text: text, ThreadID: threadID, ReplyMarkup: keyboard}, &sent); err != nil {
		return 0, err
	}
	return sent.MessageID, nil
}

// AnswerCallbackQuery answers a button press with a toast, or a pop-up when showAlert is true.
func (client *Client) AnswerCallbackQuery(ctx context.Context, queryID, text string, showAlert bool) error {
	type request struct {
		QueryID   string `json:"callback_query_id"`
		Text      string `json:"text,omitempty"`
		ShowAlert bool   `json:"show_alert,omitempty"`
	}
	return client.call(ctx, "answerCallbackQuery", request{QueryID: queryID, Text: text, ShowAlert: showAlert}, nil)
}

// EditReplyMarkup replaces the keyboard of a message; a keyboard that is already there is not an error.
func (client *Client) EditReplyMarkup(ctx context.Context, chatID, messageID int64, keyboard InlineKeyboardMarkup) error {
	type request struct {
		ChatID      int64                `json:"chat_id"`
		MessageID   int64                `json:"message_id"`
		ReplyMarkup InlineKeyboardMarkup `json:"reply_markup"`
	}
	err := client.call(ctx, "editMessageReplyMarkup", request{ChatID: chatID, MessageID: messageID, ReplyMarkup: keyboard}, nil)
	if err != nil && strings.Contains(err.Error(), notModifiedText) {
		return nil
	}
	return err
}
