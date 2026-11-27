package setup

import (
	"errors"
	"log/slog"
	"time"

	"telebrain/controllers/handler"
	settingsdomain "telebrain/domain/settings"

	"pkg/taipei"

	"github.com/gofiber/fiber/v3"
)

// detectFailures are the answers to the failures of the chat detection the operator can act on.
var detectFailures = []struct {
	cause   error
	status  int
	message string
}{
	{cause: settingsdomain.ErrDetectWhileRunning, status: fiber.StatusConflict, message: "bot 正在執行，偵測只在首次設定時可用"},
	{cause: settingsdomain.ErrBotTokenFormat, status: fiber.StatusBadRequest, message: "Bot token 格式不正確"},
	{cause: settingsdomain.ErrBotTokenRejected, status: fiber.StatusBadRequest, message: "Bot token 無效，請到 @BotFather 確認"},
	{cause: settingsdomain.ErrBotWebhookActive, status: fiber.StatusBadRequest, message: "這個 bot 設定了 webhook，請先移除 webhook 再偵測"},
	{cause: settingsdomain.ErrTelegramUnreachable, status: fiber.StatusBadGateway, message: "連不到 Telegram，請檢查網路後再試"},
}

// DetectRequest is the body of POST /settings/api/setup/detect; Token may be the secret mask.
type DetectRequest struct {
	Token string `json:"token"`
}

// DetectedBot is the bot of the token.
type DetectedBot struct {
	Username string `json:"username"`
}

// DetectedChat is one chat the bot has seen; LastAt is RFC 3339 in Taiwan time.
type DetectedChat struct {
	ChatID   int64                       `json:"chat_id"`
	Kind     settingsdomain.SeenChatKind `json:"kind"`
	Title    string                      `json:"title"`
	FromID   *int64                      `json:"from_id"`
	FromName string                      `json:"from_name"`
	LastAt   string                      `json:"last_at"`
}

// DetectResponse is the successful body of POST /settings/api/setup/detect.
type DetectResponse struct {
	OK    bool           `json:"ok"`
	Bot   DetectedBot    `json:"bot"`
	Chats []DetectedChat `json:"chats"`
}

// DetectFailureResponse is the body of a detection that failed; the setup page shows Error as it is.
type DetectFailureResponse struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
}

// Detect lists the chats the bot of a token has seen.
func (controller *Controller) Detect(req *handler.BodyRequest[DetectRequest]) error {
	detection, err := controller.chats.Handle(req.Ctx.Context(), req.Body.Token)
	if err != nil {
		for _, failure := range detectFailures {
			if errors.Is(err, failure.cause) {
				slog.WarnContext(req.Ctx.Context(), "setup chat detection failed", "error", err)
				return req.Ctx.Status(failure.status).JSON(DetectFailureResponse{Error: failure.message})
			}
		}
		return err
	}
	chats := make([]DetectedChat, 0, len(detection.Chats))
	for _, chat := range detection.Chats {
		chats = append(chats, DetectedChat{
			ChatID: chat.ChatID, Kind: chat.Kind, Title: chat.Title, FromID: chat.FromID, FromName: chat.FromName,
			LastAt: taipei.In(chat.LastAt).Format(time.RFC3339),
		})
	}
	return req.Ctx.JSON(DetectResponse{OK: true, Bot: DetectedBot{Username: detection.BotUsername}, Chats: chats})
}
