package inbox

import (
	"context"
	"errors"
	"log/slog"

	"telebrain/application/inbox/command"
	domain "telebrain/domain/inbox"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/telegram"
)

// TrackingPresser runs the tracking buttons; *AdviceRunner implements it.
type TrackingPresser interface {
	WaitLonger(ctx context.Context, id int64) (answer string, ok bool, err error)
	OfferNudge(ctx context.Context, id int64)
	TakeNudge(id int64, draftID string) (string, bool)
}

// AdviceSender sends a message the owner confirmed for an advice; *command.SendAdviceOutbound implements it.
type AdviceSender interface {
	Handle(ctx context.Context, input command.SendAdviceInput) (int64, error)
}

var _ TrackingPresser = (*AdviceRunner)(nil)

// answerOwnerOnly refuses a button that acts only for the owner to anyone but the owner.
const answerOwnerOnly = "只有擁有者可以操作這個按鈕"

// pressedByOwner reports whether the owner (chat.admin_id) pressed the button; Settings must be set.
func (buttons *Buttons) pressedByOwner(ctx context.Context, query telegram.CallbackQuery) bool {
	stored, err := buttons.Settings.Load(ctx)
	return err == nil && stored.State == settingsdomain.LoadStateLoaded && query.From.ID != 0 && query.From.ID == stored.Config.Chat.AdminID
}

// handleTracking answers a press of a button under a tracked advice, a tracking reminder or a nudge draft; it acts only
// for the owner (chat.admin_id), and any other press leaves the advice, the keyboard and the held draft as they are.
func (buttons *Buttons) handleTracking(ctx context.Context, bot BotAnswerer, query telegram.CallbackQuery, press TrackingPress) {
	if buttons.Tracking == nil || buttons.Advice == nil || buttons.Settings == nil {
		answer(ctx, bot, query.ID, answerNotRunning, false)
		return
	}
	if !buttons.pressedByOwner(ctx, query) {
		answer(ctx, bot, query.ID, answerOwnerOnly, false)
		return
	}
	clear := func() {
		if err := bot.EditReplyMarkup(ctx, query.Message.Chat.ID, query.Message.MessageID, telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{}}); err != nil {
			slog.WarnContext(ctx, "could not update the tracking keyboard", "advice", press.AdviceID, "error", err)
		}
	}
	switch press.Action {
	case "cancel":
		buttons.Tracking.TakeNudge(press.AdviceID, press.DraftID)
		answer(ctx, bot, query.ID, answerNudgeCanceled, false)
		clear()
		return
	case "send":
		buttons.sendNudge(ctx, bot, query, press, clear)
		return
	case "wait":
		text, ok, err := buttons.Tracking.WaitLonger(ctx, press.AdviceID)
		if err != nil {
			reply := adviceFailure(ctx, press.AdviceID, err)
			answer(ctx, bot, query.ID, reply.text, reply.alert)
			return
		}
		answer(ctx, bot, query.ID, text, false)
		if ok {
			clear()
		}
		return
	}
	batch, err := buttons.Advice.Get(ctx, press.AdviceID)
	if err != nil && !errors.Is(err, domain.ErrAdviceNotFound) {
		reply := adviceFailure(ctx, press.AdviceID, err)
		answer(ctx, bot, query.ID, reply.text, reply.alert)
		return
	}
	if err != nil || !batch.Open() || domain.StoredKind(batch.ResultJSON) != domain.KindTrack {
		answer(ctx, bot, query.ID, answerTrackingEnded, false)
		clear()
		return
	}
	switch press.Action {
	case "nudge":
		answer(ctx, bot, query.ID, answerNudgeDrafting, false)
		buttons.Tracking.OfferNudge(ctx, press.AdviceID)
	case "close":
		if buttons.AdviceDismiss == nil {
			answer(ctx, bot, query.ID, answerNotRunning, false)
			return
		}
		handled := domain.DismissHandled
		switch err := buttons.AdviceDismiss.Handle(ctx, press.AdviceID, &handled); {
		case err == nil:
			answer(ctx, bot, query.ID, "已結案", false)
			clear()
		case errors.Is(err, domain.ErrAdviceNotFound), errors.Is(err, domain.ErrAdviceInvalidState):
			answer(ctx, bot, query.ID, answerTrackingEnded, false)
			clear()
		case errors.Is(err, domain.ErrProcessing):
			answer(ctx, bot, query.ID, answerAdding, false)
		default:
			reply := adviceFailure(ctx, press.AdviceID, err)
			answer(ctx, bot, query.ID, reply.text, reply.alert)
		}
	}
}

// sendNudge sends the held nudge draft from the owner's account as a manual send of the advice.
func (buttons *Buttons) sendNudge(ctx context.Context, bot BotAnswerer, query telegram.CallbackQuery, press TrackingPress, clear func()) {
	if buttons.TrackingSend == nil {
		answer(ctx, bot, query.ID, answerNotRunning, false)
		return
	}
	text, found := buttons.Tracking.TakeNudge(press.AdviceID, press.DraftID)
	if !found {
		answer(ctx, bot, query.ID, answerNudgeExpired, true)
		clear()
		return
	}
	_, err := buttons.TrackingSend.Handle(ctx, command.SendAdviceInput{AdviceID: press.AdviceID, Text: text, Kind: domain.OutboundDraft})
	switch {
	case err == nil:
		answer(ctx, bot, query.ID, answerNudgeSent, false)
		clear()
	case errors.Is(err, domain.ErrAdviceNotFound), errors.Is(err, domain.ErrAdviceInvalidState):
		answer(ctx, bot, query.ID, answerTrackingEnded, false)
		clear()
	default:
		slog.WarnContext(ctx, "inbox advice nudge was not sent", "advice", press.AdviceID, "error", err)
		answer(ctx, bot, query.ID, "沒送出，請到主控台再試一次", true)
		clear()
	}
}
