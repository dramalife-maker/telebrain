package inbox

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"telebrain/domain/entityref"
	domain "telebrain/domain/inbox"
	reminder "telebrain/domain/reminder"
	"telebrain/services/telegram"

	"pkg/taipei"
)

// Tracking reminders and the nudge drafts of a tracked advice.
const (
	// MaxTrackRemindersPerTick bounds the tracking reminders one tick sends.
	MaxTrackRemindersPerTick = 3
	// nudgeDraftTTL is how long a nudge draft offered in Telegram can be sent.
	nudgeDraftTTL = 30 * time.Minute
	// trackDataPrefix opens the callback data of the tracking buttons.
	trackDataPrefix = "track:"

	answerTrackingEnded = "這則追蹤已結束"
	answerNudgeExpired  = "草稿已過期，請再按一次「催」"
	answerNudgeSent     = "已送出"
	answerNudgeCanceled = "已取消"
	answerNudgeDrafting = "正在擬催促訊息"
)

// trackingKeyboard is the row of buttons under a tracking reminder: 催, 再等 and 結案.
func trackingKeyboard(id int64) telegram.InlineKeyboardMarkup {
	return telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{{
		{Text: "催", CallbackData: fmt.Sprintf("track:nudge:%d", id)},
		{Text: "再等", CallbackData: fmt.Sprintf("track:wait:%d", id)},
		{Text: "結案", CallbackData: fmt.Sprintf("track:close:%d", id)},
	}}}
}

// nudgeKeyboard is the row of buttons under a nudge draft: 送出 and 取消.
func nudgeKeyboard(id int64, draftID string) telegram.InlineKeyboardMarkup {
	return telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{{
		{Text: "送出", CallbackData: fmt.Sprintf("track:send:%d:%s", id, draftID)},
		{Text: "取消", CallbackData: fmt.Sprintf("track:cancel:%d:%s", id, draftID)},
	}}}
}

// TrackingPress is a press of a tracking button: track:<action>:<advice id>, with the draft id for send and cancel.
type TrackingPress struct {
	Action   string
	AdviceID int64
	DraftID  string
}

// ParseTrackingData reads track:nudge|wait|close:<id> and track:send|cancel:<id>:<draft id>.
func ParseTrackingData(data string) (TrackingPress, bool) {
	rest, found := strings.CutPrefix(data, trackDataPrefix)
	if !found {
		return TrackingPress{}, false
	}
	parts := strings.Split(rest, ":")
	if len(parts) < 2 {
		return TrackingPress{}, false
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || id <= 0 {
		return TrackingPress{}, false
	}
	press := TrackingPress{Action: parts[0], AdviceID: id}
	switch press.Action {
	case "nudge", "wait", "close":
		return press, len(parts) == 2
	case "send", "cancel":
		if len(parts) != 3 || parts[2] == "" {
			return TrackingPress{}, false
		}
		press.DraftID = parts[2]
		return press, true
	}
	return TrackingPress{}, false
}

// nudgeDraft is a nudge offered in Telegram, kept until it expires.
type nudgeDraft struct {
	adviceID int64
	text     string
	expires  time.Time
}

// TrackingDrafts holds the nudge drafts offered in Telegram, in memory only.
type TrackingDrafts struct {
	mutex  sync.Mutex
	drafts map[string]nudgeDraft
}

// put keeps the draft until now plus nudgeDraftTTL and returns its id; the expired drafts are dropped.
func (drafts *TrackingDrafts) put(adviceID int64, text string, now time.Time) string {
	drafts.mutex.Lock()
	defer drafts.mutex.Unlock()
	if drafts.drafts == nil {
		drafts.drafts = map[string]nudgeDraft{}
	}
	for id, draft := range drafts.drafts {
		if !now.Before(draft.expires) {
			delete(drafts.drafts, id)
		}
	}
	raw := make([]byte, 6)
	_, _ = rand.Read(raw)
	id := hex.EncodeToString(raw)
	drafts.drafts[id] = nudgeDraft{adviceID: adviceID, text: text, expires: now.Add(nudgeDraftTTL)}
	return id
}

// take removes and returns the unexpired draft of the advice with the id.
func (drafts *TrackingDrafts) take(adviceID int64, id string, now time.Time) (string, bool) {
	drafts.mutex.Lock()
	defer drafts.mutex.Unlock()
	draft, found := drafts.drafts[id]
	delete(drafts.drafts, id)
	if !found || draft.adviceID != adviceID || !now.Before(draft.expires) {
		return "", false
	}
	return draft.text, true
}

// tracked reads the open tracked advice with the id and its tracking; found is false for any other advice.
func (runner *AdviceRunner) tracked(ctx context.Context, id int64) (domain.AdviceBatch, domain.AdviceTracking, bool, error) {
	batch, err := runner.Repo.Get(ctx, id)
	if errors.Is(err, domain.ErrAdviceNotFound) {
		return domain.AdviceBatch{}, domain.AdviceTracking{}, false, nil
	}
	if err != nil {
		return domain.AdviceBatch{}, domain.AdviceTracking{}, false, err
	}
	tracking := domain.StoredTracking(batch.ResultJSON)
	if !batch.Open() || domain.StoredKind(batch.ResultJSON) != domain.KindTrack || tracking == nil {
		return batch, domain.AdviceTracking{}, false, nil
	}
	return batch, *tracking, true, nil
}

// remindTracking sends the due tracking reminders to the home, at most MaxTrackRemindersPerTick, inside the reminder
// hours; a reminder moves the next one TrackRemindInterval past its send, and a failed send leaves it due.
func (runner *AdviceRunner) remindTracking(ctx context.Context, setup adviceSetup, now time.Time) error {
	if !setup.open || runner.chat == nil || setup.homeChatID == 0 {
		return nil
	}
	due, err := runner.Repo.DueTrackReminders(ctx, now, MaxTrackRemindersPerTick)
	if err != nil {
		return err
	}
	for _, batch := range due {
		tracking := domain.StoredTracking(batch.ResultJSON)
		if tracking == nil {
			continue
		}
		text := domain.FormatTrackingReminder(batch, *tracking, now, noticeLimit)
		if _, err := runner.chat.SendInlineKeyboard(ctx, setup.homeChatID, setup.homeThreadID, text, trackingKeyboard(batch.ID)); err != nil {
			slog.WarnContext(ctx, "inbox advice tracking reminder failed", "batch", batch.ID, "error", err)
			continue
		}
		sent := runner.Now()
		if _, err := runner.Repo.SetTrackRemind(ctx, batch.ID, sent.Add(domain.TrackRemindInterval), sent); err != nil {
			return err
		}
		runner.Reminders.Record(ctx, reminder.Advice, []string{reminder.AdviceSubject(batch.ID)}, sent)
	}
	return nil
}

// checkCounterparts re-evaluates tracked advice by the messages whom they wait on sent outside their topic: inbound,
// analyzable, from a counterpart, after the tracking started and not seen yet. It runs at most budget re-evaluations and
// returns how many it ran. The messages are marked seen whatever the outcome and stay unowned.
func (runner *AdviceRunner) checkCounterparts(ctx context.Context, open []domain.AdviceBatch, whitelist []int64, records []domain.Record, budget int, now time.Time) error {
	for _, batch := range open {
		if budget <= 0 {
			return nil
		}
		if !slices.Contains(whitelist, batch.SourceChatID) || domain.StoredKind(batch.ResultJSON) != domain.KindTrack {
			continue
		}
		tracking := domain.StoredTracking(batch.ResultJSON)
		if tracking == nil || len(tracking.CounterpartIDs) == 0 {
			continue
		}
		since, known := tracking.SinceTime()
		if !known {
			continue
		}
		var replies []domain.Record
		for _, record := range records {
			at, err := time.Parse(time.RFC3339, record.Date)
			if err != nil || !at.After(since) || record.Direction != domain.In || !record.Analyzable() || batch.SameTopic(record) ||
				!slices.Contains(tracking.CounterpartIDs, record.FromID) || tracking.HasSeen(domain.SeenKey(record.ChatID, record.MessageID)) {
				continue
			}
			replies = append(replies, record)
		}
		if len(replies) == 0 {
			continue
		}
		budget--
		if err := runner.runCounterpart(ctx, batch, *tracking, replies, now); err != nil {
			return err
		}
	}
	return nil
}

// runCounterpart has a tracked advice re-evaluated by its counterpart's messages from elsewhere and writes the outcome;
// the watermark of the advice stays.
func (runner *AdviceRunner) runCounterpart(ctx context.Context, batch domain.AdviceBatch, tracking domain.AdviceTracking, replies []domain.Record, now time.Time) error {
	keys := make([]string, 0, len(replies))
	for _, record := range replies {
		keys = append(keys, domain.SeenKey(record.ChatID, record.MessageID))
	}
	raw, err := runner.Analyzer.Reevaluate(ctx, batch.BuildCounterpartReevalInput(replies), domain.ReevalTracked, taiwanDay(now), nil, runner.OwnerHabits.For(ctx, batch.SourceChatID)...)
	var outcome domain.ReevalOutcome
	if err == nil {
		outcome, err = domain.ParseReevalOutput(raw, domain.ReevalTracked)
	}
	if err != nil {
		slog.ErrorContext(ctx, "inbox advice counterpart re-evaluation failed", "batch", batch.ID, "error", err)
	}
	if _, saveErr := runner.Repo.SaveTracking(ctx, batch.ID, tracking.WithSeen(keys...), nil, runner.Now()); saveErr != nil || err != nil {
		return saveErr
	}
	current, found, readErr := runner.trackedBatch(ctx, batch.ID)
	if readErr != nil || !found {
		return readErr
	}
	watermark := int64(0)
	if current.ReevalWatermark != nil {
		watermark = *current.ReevalWatermark
	}
	switch outcome.Decision {
	case domain.ReevalResolved:
		committed, err := runner.Repo.CommitReevalResolved(ctx, current.ID, now, watermark, nil)
		if err != nil || !committed {
			return err
		}
		runner.noticeResolved(ctx, current, now)
	case domain.ReevalUpdate:
		warnTrimmed(ctx, current.ID, *outcome.Update)
		change, err := runner.contentChange(ctx, current, outcome.Update, nil, now)
		if err != nil {
			slog.ErrorContext(ctx, "inbox advice counterpart re-evaluation failed", "batch", current.ID, "error", err)
			return nil
		}
		committed, err := runner.Repo.CommitReevalChange(ctx, current.ID, change, watermark, nil, runner.Now())
		if err != nil || !committed {
			return err
		}
		runner.editNotice(ctx, current, domain.FormatInboxAdviceNotification(current, outcome.Update.WithStoredTitle(current.ResultJSON), noticeLimit))
	}
	return nil
}

// trackedBatch reads the advice with the id; found is false when it is no longer open and tracked.
func (runner *AdviceRunner) trackedBatch(ctx context.Context, id int64) (domain.AdviceBatch, bool, error) {
	batch, _, found, err := runner.tracked(ctx, id)
	return batch, found, err
}

// DraftNudge has a nudge drafted for the open tracked advice with the id: NudgePrefix and a question about what the
// owner waits for. The errors are domain.ErrAdviceNotFound, domain.ErrAdviceInvalidState, domain.AutoDraftRefusal and
// the errors of the analysis.
func (runner *AdviceRunner) DraftNudge(ctx context.Context, id int64) (string, error) {
	batch, _, found, err := runner.tracked(ctx, id)
	if err != nil {
		return "", err
	}
	if !found {
		if batch.ID == 0 {
			return "", domain.ErrAdviceNotFound
		}
		return "", domain.ErrAdviceInvalidState
	}
	now := runner.Now()
	records, err := runner.Store.Window(now.Add(-adviceWindow), now)
	if err != nil {
		return "", err
	}
	raw, err := runner.Analyzer.DraftNudge(ctx, batch.BuildReevalInput(records, true))
	if err != nil {
		return "", err
	}
	return domain.ParseNudge(raw)
}

// NudgeSent moves the next reminder of a tracked advice TrackRemindInterval past a nudge sent for it.
func (runner *AdviceRunner) NudgeSent(ctx context.Context, id int64) {
	now := runner.Now()
	if _, err := runner.Repo.SetTrackRemind(ctx, id, now.Add(domain.TrackRemindInterval), now); err != nil {
		slog.WarnContext(ctx, "inbox advice tracking reminder could not be moved after a nudge", "batch", id, "error", err)
	}
}

// WaitLonger moves the next reminder of an open tracked advice TrackRemindInterval past now and returns the answer to
// show; ok is false when the advice is not an open tracked one.
func (runner *AdviceRunner) WaitLonger(ctx context.Context, id int64) (answer string, ok bool, err error) {
	now := runner.Now()
	next := now.Add(domain.TrackRemindInterval)
	moved, err := runner.Repo.SetTrackRemind(ctx, id, next, now)
	if err != nil || !moved {
		return answerTrackingEnded, false, err
	}
	local := taipei.In(next)
	return fmt.Sprintf("好，%d/%d 再提醒你", int(local.Month()), local.Day()), true, nil
}

// OfferNudge drafts a nudge for the advice and sends it to the home of the advice with the buttons 送出 and 取消; a draft
// the check refuses is sent without them and says it must be edited in the console.
func (runner *AdviceRunner) OfferNudge(ctx context.Context, id int64) {
	runner.attached.Lock()
	chat := runner.noticeChat
	runner.attached.Unlock()
	if chat == nil {
		return
	}
	batch, err := runner.Repo.Get(ctx, id)
	if err != nil {
		slog.WarnContext(ctx, "inbox advice nudge could not read the advice", "batch", id, "error", err)
		return
	}
	heading := "催促草稿 " + adviceRef(id)
	draft, err := runner.DraftNudge(ctx, id)
	var refusal domain.AutoDraftRefusal
	text, keyboard := "", telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{}}
	switch {
	case errors.As(err, &refusal):
		text = heading + "\n\n" + refusal.Draft + "\n\n" + refusal.Error() + "，請到主控台修改後再送出。"
	case errors.Is(err, domain.ErrAdviceNotFound), errors.Is(err, domain.ErrAdviceInvalidState):
		text = heading + "\n\n" + answerTrackingEnded
	case err != nil:
		slog.WarnContext(ctx, "inbox advice nudge draft failed", "batch", id, "error", err)
		text = heading + "\n\n草稿沒寫成，請稍後再按一次「催」。"
	default:
		text = heading + "（30 分鐘內有效）\n\n" + draft
		keyboard = nudgeKeyboard(id, runner.drafts.put(id, draft, runner.Now()))
	}
	if _, err := chat.SendInlineKeyboard(ctx, batch.HomeChatID, batch.HomeThreadID, text, keyboard); err != nil {
		slog.WarnContext(ctx, "inbox advice nudge draft could not be offered", "batch", id, "error", err)
	}
}

// TakeNudge removes and returns the nudge draft of the advice with the draft id while it has not expired.
func (runner *AdviceRunner) TakeNudge(id int64, draftID string) (string, bool) {
	return runner.drafts.take(id, draftID, runner.Now())
}

// adviceRef is the reference of an advice as the notices show it.
func adviceRef(id int64) string { return entityref.Format(entityref.Advice, id) }
