package telegram

import "context"

// MenuButton is the button beside the message box of a chat with the bot.
type MenuButton struct {
	Type   string      `json:"type"`
	Text   string      `json:"text,omitempty"`
	WebApp *WebAppInfo `json:"web_app,omitempty"`
}

// WebAppInfo is the Mini App a button opens.
type WebAppInfo struct {
	URL string `json:"url"`
}

// WebAppMenuButton is a button labelled text that opens the Mini App at url.
func WebAppMenuButton(text, url string) MenuButton {
	return MenuButton{Type: "web_app", Text: text, WebApp: &WebAppInfo{URL: url}}
}

// DefaultMenuButton is the button a chat has until one is set.
func DefaultMenuButton() MenuButton { return MenuButton{Type: "default"} }

// SetChatMenuButton sets the menu button of the private chat chatID.
func (client *Client) SetChatMenuButton(ctx context.Context, chatID int64, button MenuButton) error {
	type request struct {
		ChatID     int64      `json:"chat_id"`
		MenuButton MenuButton `json:"menu_button"`
	}
	return client.call(ctx, "setChatMenuButton", request{ChatID: chatID, MenuButton: button}, nil)
}
