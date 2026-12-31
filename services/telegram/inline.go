package telegram

import (
	"context"
	"strings"
)

// InlineKeyboardButton is a button of a message that answers with CallbackData or opens WebApp; one of them is set.
type InlineKeyboardButton struct {
	Text         string `json:"text"`
	CallbackData string `json:"callback_data,omitempty"`
	// WebApp is allowed in a private chat with the bot only.
	WebApp *WebAppInfo `json:"web_app,omitempty"`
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
	return client.sendKeyboard(ctx, chatID, threadID, text, keyboard, "", false)
}

// SendInlineKeyboardHTML is SendInlineKeyboard with text as Telegram HTML; the caller escapes what is not markup.
func (client *Client) SendInlineKeyboardHTML(ctx context.Context, chatID int64, threadID *int64, text string, keyboard InlineKeyboardMarkup) (int64, error) {
	return client.sendKeyboard(ctx, chatID, threadID, text, keyboard, parseModeHTML, false)
}

// SendInlineKeyboardQuietly is SendInlineKeyboard without a sound.
func (client *Client) SendInlineKeyboardQuietly(ctx context.Context, chatID int64, threadID *int64, text string, keyboard InlineKeyboardMarkup) (int64, error) {
	return client.sendKeyboard(ctx, chatID, threadID, text, keyboard, "", true)
}

func (client *Client) sendKeyboard(ctx context.Context, chatID int64, threadID *int64, text string, keyboard InlineKeyboardMarkup, parseMode string, silent bool) (int64, error) {
	type request struct {
		ChatID      int64                `json:"chat_id"`
		Text        string               `json:"text"`
		ParseMode   string               `json:"parse_mode,omitempty"`
		ThreadID    *int64               `json:"message_thread_id,omitempty"`
		Silent      bool                 `json:"disable_notification,omitempty"`
		ReplyMarkup InlineKeyboardMarkup `json:"reply_markup"`
	}
	if keyboard.InlineKeyboard == nil {
		keyboard.InlineKeyboard = [][]InlineKeyboardButton{}
	}
	return client.place(ctx, chatID, threadID, text, messageLimit, func(to Destination, content string) (int64, error) {
		var sent sentMessage
		err := client.call(ctx, "sendMessage", request{ChatID: chatID, Text: content, ParseMode: parseMode, ThreadID: to.ThreadID, Silent: silent, ReplyMarkup: keyboard}, &sent)
		return sent.MessageID, err
	})
}

// EditMessageText replaces the text and the keyboard of a message; an empty keyboard removes the buttons, and a text
// that is already there is not an error.
func (client *Client) EditMessageText(ctx context.Context, chatID, messageID int64, text string, keyboard InlineKeyboardMarkup) error {
	return client.editKeyboardText(ctx, chatID, messageID, text, keyboard, "")
}

// EditMessageHTML is EditMessageText with text as Telegram HTML; the caller escapes what is not markup.
func (client *Client) EditMessageHTML(ctx context.Context, chatID, messageID int64, text string, keyboard InlineKeyboardMarkup) error {
	return client.editKeyboardText(ctx, chatID, messageID, text, keyboard, parseModeHTML)
}

func (client *Client) editKeyboardText(ctx context.Context, chatID, messageID int64, text string, keyboard InlineKeyboardMarkup, parseMode string) error {
	type request struct {
		ChatID      int64                `json:"chat_id"`
		MessageID   int64                `json:"message_id"`
		Text        string               `json:"text"`
		ParseMode   string               `json:"parse_mode,omitempty"`
		ReplyMarkup InlineKeyboardMarkup `json:"reply_markup"`
	}
	if keyboard.InlineKeyboard == nil {
		keyboard.InlineKeyboard = [][]InlineKeyboardButton{}
	}
	err := client.call(ctx, "editMessageText", request{ChatID: chatID, MessageID: messageID, Text: client.editedText(messageID, text), ParseMode: parseMode, ReplyMarkup: keyboard}, nil)
	if err != nil && strings.Contains(err.Error(), notModifiedText) {
		return nil
	}
	return err
}

// SendReply sends text as a reply to a message and returns the id of the new message; a nil threadID targets the
// General topic.
func (client *Client) SendReply(ctx context.Context, chatID int64, threadID *int64, replyTo int64, text string) (int64, error) {
	return client.place(ctx, chatID, threadID, text, messageLimit, func(to Destination, content string) (int64, error) {
		var sent sentMessage
		payload := sendMessageRequest{ChatID: chatID, Text: content, ThreadID: to.ThreadID, ReplyParameters: replyIn(to, &replyParameters{MessageID: replyTo})}
		err := client.call(ctx, "sendMessage", payload, &sent)
		return sent.MessageID, err
	})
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
