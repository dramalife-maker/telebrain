package inbox

import (
	"encoding/json"
	"errors"
	"fmt"

	"telebrain/application/inbox/command"
	"telebrain/controllers/handler"
	domain "telebrain/domain/inbox"
	"telebrain/domain/userclient"

	"github.com/gofiber/fiber/v3"
)

// Texts of the answers of a send from the owner's account.
const (
	textPeerFlood     = "Telegram 暫時限制這個帳號發訊，請稍後再試"
	textNotConnected  = "個人帳號未連線"
	textSendUnavail   = "服務未就緒，無法代發"
	textFloodWaitFmt  = "Telegram 要求暫緩 %d 秒再送"
	textAdviceNotOpen = "這則建議已處理或已略過，不能再送"
)

// WithAdviceSend serves POST /api/inbox/advice/{id}/send with send and returns the controller.
func (controller *Controller) WithAdviceSend(send *command.SendAdviceOutbound) *Controller {
	controller.sendAs = send
	return controller
}

// SendAsOwner is POST /api/inbox/advice/{id}/send: the text the owner confirmed goes out from the owner's Telegram
// account. A refusal or failure answers with its error text and never echoes the message.
func (controller *Controller) SendAsOwner(req *handler.EmptyRequest) error {
	ctx := req.Ctx
	if controller.sendAs == nil {
		return refuse(ctx, fiber.StatusServiceUnavailable, textSendUnavail)
	}
	id, valid := candidateID(ctx)
	if !valid {
		return refuse(ctx, fiber.StatusNotFound, textAdviceNotFound)
	}
	var body struct {
		Text           *string `json:"text"`
		OriginKind     string  `json:"origin_kind"`
		QuestionIndex  *int    `json:"question_index"`
		IdempotencyKey string  `json:"idempotency_key"`
	}
	if err := json.Unmarshal(ctx.Req().Body(), &body); err != nil || body.Text == nil {
		return refuse(ctx, fiber.StatusBadRequest, textBadRequest)
	}
	messageID, err := controller.sendAs.Handle(ctx.Context(), command.SendAdviceInput{
		AdviceID: id, Text: *body.Text, Kind: body.OriginKind, QuestionIndex: body.QuestionIndex, IdempotencyKey: body.IdempotencyKey,
	})
	if err == nil {
		return ctx.JSON(fiber.Map{"ok": true, "message_id": messageID})
	}
	status, message := sendRefusal(err)
	return refuse(ctx, status, message)
}

// sendRefusal is the status and text a failed send answers with.
func sendRefusal(err error) (int, string) {
	var wait *userclient.FloodWaitError
	var flood *userclient.PeerFloodError
	switch {
	case errors.Is(err, domain.ErrAdviceSendDisabled):
		return fiber.StatusForbidden, domain.ErrAdviceSendDisabled.Error()
	case errors.Is(err, domain.ErrAdviceNotFound):
		return fiber.StatusNotFound, textAdviceNotFound
	case errors.Is(err, domain.ErrAdviceInvalidState):
		return fiber.StatusBadRequest, textAdviceNotOpen
	case errors.Is(err, domain.ErrSendText), errors.Is(err, domain.ErrSendPlaceholder), errors.Is(err, domain.ErrSendKind), errors.Is(err, domain.ErrSendKey):
		return fiber.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrSendInProgress):
		return fiber.StatusConflict, domain.ErrSendInProgress.Error()
	case errors.As(err, &wait):
		return fiber.StatusTooManyRequests, fmt.Sprintf(textFloodWaitFmt, wait.Seconds)
	case errors.As(err, &flood):
		return fiber.StatusTooManyRequests, textPeerFlood
	case errors.Is(err, userclient.ErrNotConnected):
		return fiber.StatusServiceUnavailable, textNotConnected
	case errors.Is(err, domain.ErrSendFailed):
		return fiber.StatusBadGateway, domain.ErrSendFailed.Error()
	default:
		return fiber.StatusInternalServerError, domain.ErrSendFailed.Error()
	}
}
