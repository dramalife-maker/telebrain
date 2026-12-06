package supervisor

import (
	"context"
	"log/slog"
	"strings"

	settingsdomain "telebrain/domain/settings"
	"telebrain/services/telegram"
)

// menuButtonLabel is the text of the menu button that opens the Mini App.
const menuButtonLabel = "telebrain"

// menuSetter sets the menu button of a chat.
type menuSetter interface {
	SetChatMenuButton(ctx context.Context, chatID int64, button telegram.MenuButton) error
}

// menuButton remembers whether this process asked for the Mini App button, which a later apply of settings must take
// back. The default button is sent only for that: a menu button the owner customised with BotFather is never touched.
type menuButton struct {
	isWebApp bool
}

// apply makes the menu button of the private chat of the owner open the Mini App while it is enabled with a public URL,
// and sets it back to the default one when it is no longer, if this process set it. A failure is logged only.
func (menu *menuButton) apply(ctx context.Context, setter menuSetter, config settingsdomain.Config) {
	url := strings.TrimSpace(config.MiniApp.PublicURL)
	var button telegram.MenuButton
	switch {
	case config.MiniApp.Enabled && url != "":
		button = telegram.WebAppMenuButton(menuButtonLabel, url)
		menu.isWebApp = true
	case menu.isWebApp:
		button = telegram.DefaultMenuButton()
	default:
		return
	}
	if err := setter.SetChatMenuButton(ctx, config.Chat.AdminID, button); err != nil {
		slog.WarnContext(ctx, "could not set the menu button of the owner chat", "type", button.Type, "error", err)
		return
	}
	menu.isWebApp = button.Type == "web_app"
}
