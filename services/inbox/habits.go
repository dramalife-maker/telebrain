package inbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"telebrain/domain/event"
	"telebrain/domain/hometopic"
	domain "telebrain/domain/inbox"
	"telebrain/domain/memory"
	settingsdomain "telebrain/domain/settings"
	reminders "telebrain/services/reminder"
	"telebrain/services/telegram"

	"pkg/taipei"
)

// habitHour is the Taiwan hour from which the daily habit run is due.
const habitHour = 21

// habitDataPrefix starts the callback data of the habit buttons: habit:adopt:<id> and habit:reject:<id>.
const habitDataPrefix = "habit:"

// The actions of the habit buttons.
const (
	habitAdopt  = "adopt"
	habitReject = "reject"
)

// OwnerHabits reads the adopted habits a prompt about a source chat carries.
type OwnerHabits struct {
	Repo     domain.HabitRepository
	Settings settingsdomain.Repository
	// Now is the clock; time.Now in production.
	Now func() time.Time
}

// For returns the habits for the chat: none while the feature is off, on a nil receiver, or when they cannot be read,
// which is logged.
func (habits *OwnerHabits) For(ctx context.Context, chatID int64) []string {
	if habits == nil {
		return nil
	}
	stored, err := habits.Settings.Load(ctx)
	if err == nil && (stored.State != settingsdomain.LoadStateLoaded || !stored.Config.Features.HabitLearning) {
		return nil
	}
	var adopted []domain.Habit
	if err == nil {
		adopted, err = habits.Repo.Adopted(ctx, memory.Today(habits.Now()))
	}
	if err != nil {
		slog.WarnContext(ctx, "could not read the owner habits", "error", err)
		return nil
	}
	return domain.PromptHabits(adopted, chatID)
}

// Texts of the answers to the habit buttons.
const (
	answerHabitAdopted  = "已採用"
	answerHabitRejected = "已記下，30 天內不再提"
	answerHabitHandled  = "已處理"
	answerHabitStale    = "這個按鈕已失效"
	answerHabitFull     = "記憶已滿，請先整理"
	answerHabitFailed   = "處理失敗，請稍後再試"
)

// HabitAnalyzer runs the isolated turn that proposes habits and returns the raw answer of the agent.
type HabitAnalyzer interface {
	ProposeHabits(ctx context.Context, input domain.HabitInput) (string, error)
}

// HabitChat sends and rewrites the message of the proposals; *telegram.Client implements it.
type HabitChat interface {
	SendInlineKeyboard(ctx context.Context, chatID int64, threadID *int64, text string, keyboard telegram.InlineKeyboardMarkup) (int64, error)
	EditMessageText(ctx context.Context, chatID, messageID int64, text string, keyboard telegram.InlineKeyboardMarkup) error
}

// HabitRunner proposes habits from the owner's decisions of the day and answers the buttons under the proposals.
type HabitRunner struct {
	Repo     domain.HabitRepository
	Analyzer HabitAnalyzer
	// Settings say who the owner is.
	Settings settingsdomain.Repository
	// Publisher hears of every memory an adoption writes.
	Publisher event.Publisher
	// Reminders keeps the message of the proposals inside the reminder hours; nil sends at any hour.
	Reminders *reminders.Delivery
	// Now is the clock; time.Now in production.
	Now func() time.Time

	attached sync.Mutex
	chat     HabitChat
	// messages is held while the proposals of a message and its text change together; it guards retryAt and
	// delivered.
	messages sync.Mutex
	// retryAt is the earliest moment a failed send is tried again.
	retryAt time.Time
	// delivered holds the proposals whose message went out but could not be recorded; they are not sent again while the
	// app runs.
	delivered map[int64]bool
}

const (
	// habitRetryAfter is how long a failed send of the proposals waits before it is tried again.
	habitRetryAfter = 10 * time.Minute
	// habitSendWithin is how long after it was proposed a proposal without a message is still sent.
	habitSendWithin = 24 * time.Hour
)

// Attach sets the bot the proposals are sent through and returns the function that takes it away.
func (runner *HabitRunner) Attach(chat HabitChat) (detach func()) {
	runner.setChat(chat)
	return func() { runner.setChat(nil) }
}

func (runner *HabitRunner) setChat(chat HabitChat) {
	runner.attached.Lock()
	defer runner.attached.Unlock()
	runner.chat = chat
}

func (runner *HabitRunner) bot() HabitChat {
	runner.attached.Lock()
	defer runner.attached.Unlock()
	return runner.chat
}

func habitDue(now time.Time) bool { return taipei.In(now).Hour() >= habitHour }

// Tick sends the proposals that have no message yet while the reminder hours are open, then does the daily run when it is
// due: at the first call of a Taiwan day from habitHour on, with the feature on, a home and a bot. The day is marked as
// run first, so a failure is not retried. It ends the proposals still pending and, when the owner decided something
// that day, has habits proposed and sends them to the home; outside the reminder hours they are stored and sent at the
// opening.
func (runner *HabitRunner) Tick(ctx context.Context, config settingsdomain.Config) error {
	now := runner.Now()
	chat := runner.bot()
	if !config.Features.HabitLearning || chat == nil || config.Chat.GroupID == 0 {
		return nil
	}
	open := runner.Reminders.Open(config, now)
	if open {
		if err := runner.sendUnsent(ctx, chat, config, now); err != nil {
			slog.ErrorContext(ctx, "could not send the habit proposals kept for the reminder hours", "error", err)
		}
	}
	if !habitDue(now) {
		return nil
	}
	today := memory.Today(now)
	last, err := runner.Repo.RunDate(ctx)
	if err != nil || last == today {
		return err
	}
	if err := runner.Repo.SetRunDate(ctx, today); err != nil {
		return err
	}
	if err := runner.expire(ctx, chat, today); err != nil {
		return err
	}
	input, err := runner.input(ctx, now)
	if err != nil || len(input.Decisions) == 0 {
		return err
	}
	raw, err := runner.Analyzer.ProposeHabits(ctx, input)
	if err != nil {
		return fmt.Errorf("propose habits: %w", err)
	}
	proposals, warnings, err := domain.ParseHabits(raw, input)
	if err != nil {
		return fmt.Errorf("read the proposed habits: %w", err)
	}
	for _, warning := range warnings {
		slog.WarnContext(ctx, "habit proposals were cut", "warning", warning)
	}
	if len(proposals) == 0 {
		return nil
	}
	for index := range proposals {
		proposals[index].RunDate = today
	}
	return runner.send(ctx, chat, config, proposals, open, now)
}

// input is what the turn of the day reads.
func (runner *HabitRunner) input(ctx context.Context, now time.Time) (domain.HabitInput, error) {
	var input domain.HabitInput
	var err error
	if input.Decisions, err = runner.Repo.DecisionsSince(ctx, dayStart(now), domain.MaxHabitDecisions); err != nil || len(input.Decisions) == 0 {
		return input, err
	}
	if input.Adopted, err = runner.Repo.Adopted(ctx, memory.Today(now)); err != nil {
		return input, err
	}
	input.Rejected, err = runner.Repo.RejectedSince(ctx, now.Add(-domain.HabitRejectionMemory))
	return input, err
}

// expire ends the pending proposals and takes the buttons off their messages; a message that cannot be rewritten is
// only logged.
func (runner *HabitRunner) expire(ctx context.Context, chat HabitChat, today string) error {
	runner.messages.Lock()
	defer runner.messages.Unlock()
	expired, err := runner.Repo.ExpirePending(ctx)
	if err != nil {
		return err
	}
	rewritten := map[int64]bool{}
	for _, proposal := range expired {
		if proposal.MessageID == nil || rewritten[*proposal.MessageID] {
			continue
		}
		rewritten[*proposal.MessageID] = true
		runner.rewrite(ctx, chat, *proposal.MessageChatID, *proposal.MessageID, today)
	}
	return nil
}

// send stores the proposals and, when the reminder hours are open, sends them in one message to the home and records
// that message.
func (runner *HabitRunner) send(ctx context.Context, chat HabitChat, config settingsdomain.Config, proposals []domain.HabitSuggestion, open bool, now time.Time) error {
	runner.messages.Lock()
	defer runner.messages.Unlock()
	stored, err := runner.Repo.Propose(ctx, proposals, now)
	if err != nil || !open {
		return err
	}
	return runner.sendStored(ctx, chat, config, stored, now)
}

// sendUnsent sends the pending proposals that have no message yet and were proposed less than a day ago, when the
// reminder hours are open now. A failed send is tried again after habitRetryAfter at the earliest.
func (runner *HabitRunner) sendUnsent(ctx context.Context, chat HabitChat, config settingsdomain.Config, now time.Time) error {
	runner.messages.Lock()
	defer runner.messages.Unlock()
	if now.Before(runner.retryAt) {
		return nil
	}
	unsent, err := runner.Repo.Unsent(ctx)
	if err != nil {
		return err
	}
	due := make([]domain.HabitSuggestion, 0, len(unsent))
	for _, proposal := range unsent {
		if !runner.delivered[proposal.Suggestion.ID] && now.Sub(proposal.ProposedAt) < habitSendWithin {
			due = append(due, proposal.Suggestion)
		}
	}
	if len(due) == 0 {
		return nil
	}
	return runner.sendStored(ctx, chat, config, due, now)
}

// sendStored sends stored proposals in one message to the home and records that message; the caller holds messages. A
// failed send holds the next try back; a message that went out but could not be recorded is not sent again.
func (runner *HabitRunner) sendStored(ctx context.Context, chat HabitChat, config settingsdomain.Config, stored []domain.HabitSuggestion, now time.Time) error {
	adopted, err := runner.Repo.Adopted(ctx, memory.Today(now))
	if err != nil {
		return err
	}
	text, keyboard := habitMessage(stored, adopted)
	messageID, err := chat.SendInlineKeyboard(hometopic.To(ctx, hometopic.Inbox), config.Chat.GroupID, config.Chat.HomeThreadID, text, keyboard)
	if err != nil {
		runner.retryAt = now.Add(habitRetryAfter)
		return fmt.Errorf("send the habit proposals: %w", err)
	}
	ids := make([]int64, len(stored))
	for index, proposal := range stored {
		ids[index] = proposal.ID
	}
	if err := runner.Repo.SetMessage(ctx, ids, config.Chat.GroupID, messageID); err != nil {
		if runner.delivered == nil {
			runner.delivered = map[int64]bool{}
		}
		for _, id := range ids {
			runner.delivered[id] = true
		}
		return err
	}
	return nil
}

// rewrite shows the message of the proposals as they stand now.
func (runner *HabitRunner) rewrite(ctx context.Context, chat HabitChat, chatID, messageID int64, today string) {
	proposals, err := runner.Repo.OfMessage(ctx, chatID, messageID)
	if err != nil || len(proposals) == 0 {
		if err != nil {
			slog.WarnContext(ctx, "could not read the habit proposals of a message", "error", err)
		}
		return
	}
	adopted, err := runner.Repo.Adopted(ctx, today)
	if err != nil {
		slog.WarnContext(ctx, "could not read the adopted habits", "error", err)
		return
	}
	text, keyboard := habitMessage(proposals, adopted)
	if err := chat.EditMessageText(ctx, chatID, messageID, text, keyboard); err != nil {
		slog.WarnContext(ctx, "could not rewrite the habit proposals", "error", err)
	}
}

// habitMessage is the text of the proposals with an adopt and a reject button for every pending one; adopted gives the
// number of a replaced habit.
func habitMessage(proposals []domain.HabitSuggestion, adopted []domain.Habit) (string, telegram.InlineKeyboardMarkup) {
	rows := [][]telegram.InlineKeyboardButton{}
	lines := make([]string, 0, len(proposals))
	for _, proposal := range proposals {
		replaces := 0
		if proposal.ReplacesMemoryID != nil {
			replaces = 1 + slices.IndexFunc(adopted, func(habit domain.Habit) bool { return habit.MemoryID == *proposal.ReplacesMemoryID })
		}
		line := fmt.Sprintf("%d. ", proposal.Slot)
		switch proposal.Status {
		case domain.HabitAdopted:
			if replaces > 0 {
				line += fmt.Sprintf("✅ 已修改第 %d 條：%s", replaces, proposal.Text)
			} else {
				line += "✅ 已採用：" + proposal.Text
			}
		case domain.HabitRejected:
			line += "✖ 不要：" + proposal.Text + "（30 天內不再提）"
		case domain.HabitExpired:
			line += "⌛ 已過期：" + proposal.Text
		default:
			if replaces > 0 {
				line += fmt.Sprintf("修改第 %d 條：", replaces)
			}
			line += proposal.Text + "〔" + habitScope(proposal) + "〕"
			if proposal.Reason != "" {
				line += "\n    " + proposal.Reason
			}
			rows = append(rows, []telegram.InlineKeyboardButton{
				{Text: fmt.Sprintf("✅ 採用 %d", proposal.Slot), CallbackData: habitData(habitAdopt, proposal.ID)},
				{Text: fmt.Sprintf("✖ 不要 %d", proposal.Slot), CallbackData: habitData(habitReject, proposal.ID)},
			})
		}
		lines = append(lines, line)
	}
	title := "🧠 今天學到的習慣"
	if len(rows) > 0 {
		title += fmt.Sprintf("（%d 條，請確認）", len(rows))
	}
	return title + "\n\n" + strings.Join(lines, "\n"), telegram.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func habitScope(proposal domain.HabitSuggestion) string {
	switch {
	case proposal.ChatID == nil:
		return "全部"
	case proposal.ChatTitle != nil:
		return *proposal.ChatTitle
	default:
		return fmt.Sprintf("Chat %d", *proposal.ChatID)
	}
}

func habitData(action string, id int64) string {
	return fmt.Sprintf("%s%s:%d", habitDataPrefix, action, id)
}

func parseHabitData(data string) (action string, id int64, ok bool) {
	action, number, found := strings.Cut(strings.TrimPrefix(data, habitDataPrefix), ":")
	id, err := strconv.ParseInt(number, 10, 64)
	return action, id, found && err == nil && (action == habitAdopt || action == habitReject)
}

// HabitPress is a press of a habit button: who pressed which action of which proposal, on which message.
type HabitPress struct {
	PresserID int64
	Action    string
	ID        int64
	ChatID    int64
	MessageID int64
}

// Press adopts or rejects a proposal for the owner (chat.admin_id) pressing the button on its message, rewrites that
// message and returns the answer to show; alert asks for a pop-up. Every other press changes nothing.
func (runner *HabitRunner) Press(ctx context.Context, press HabitPress) (answer string, alert bool) {
	stored, err := runner.Settings.Load(ctx)
	if err != nil || stored.State != settingsdomain.LoadStateLoaded || press.PresserID == 0 || press.PresserID != stored.Config.Chat.AdminID {
		return answerNotAllowed, false
	}
	runner.messages.Lock()
	defer runner.messages.Unlock()
	proposal, err := runner.Repo.Suggestion(ctx, press.ID)
	switch {
	case errors.Is(err, domain.ErrHabitNotFound):
		return answerHabitStale, false
	case err != nil:
		slog.ErrorContext(ctx, "could not read a habit proposal", "proposal", press.ID, "error", err)
		return answerHabitFailed, true
	case proposal.MessageID == nil || *proposal.MessageID != press.MessageID || *proposal.MessageChatID != press.ChatID:
		return answerHabitStale, false
	case proposal.Status != domain.HabitPending:
		return answerHabitHandled, false
	}
	now := runner.Now()
	answer = answerHabitRejected
	if press.Action == habitAdopt {
		answer, err = answerHabitAdopted, runner.Repo.Adopt(ctx, press.ID, now)
	} else {
		err = runner.Repo.Reject(ctx, press.ID, now)
	}
	switch {
	case errors.Is(err, memory.ErrAtLimit):
		return answerHabitFull, true
	case errors.Is(err, domain.ErrHabitHandled):
		return answerHabitHandled, false
	case err != nil:
		slog.ErrorContext(ctx, "could not decide a habit proposal", "proposal", press.ID, "error", err)
		return answerHabitFailed, true
	}
	if press.Action == habitAdopt {
		runner.Publisher.Publish(event.TopicMemory)
	}
	if chat := runner.bot(); chat != nil {
		runner.rewrite(ctx, chat, press.ChatID, press.MessageID, memory.Today(now))
	}
	return answer, false
}
