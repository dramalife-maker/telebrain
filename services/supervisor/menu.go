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

// syncMenuButton makes the menu button of the private chat of the owner open the Mini App while it is enabled with a
// public URL, and the default one otherwise. A failure is logged only.
func syncMenuButton(ctx context.Context, setter menuSetter, config settingsdomain.Config) {
	button := telegram.DefaultMenuButton()
	if url := strings.TrimSpace(config.MiniApp.PublicURL); config.MiniApp.Enabled && url != "" {
		button = telegram.WebAppMenuButton(menuButtonLabel, url)
	}
	if err := setter.SetChatMenuButton(ctx, config.Chat.AdminID, button); err != nil {
		slog.WarnContext(ctx, "could not set the menu button of the owner chat", "type", button.Type, "error", err)
	}
}
