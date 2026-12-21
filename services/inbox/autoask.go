package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"pkg/taipei"
	"telebrain/domain/entityref"
	domain "telebrain/domain/inbox"
	"telebrain/domain/reminder"
	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/userclient"
)

// PauseAutoAskData is the callback data of the button that pauses automatic asking; it carries no parameter.
const PauseAutoAskData = "autoask:pause"

// Texts of the notices of automatic asking.
const (
	autoAskPausedAnswer  = "已暫停自動詢問"
	autoAskRejectedText  = "⚠️ 這則沒有自動送出\n建議 %s 的草稿沒自動送：%s。草稿改了才會再試。"
	autoAskFailedText    = "⚠️ 自動詢問沒有送出\n建議 %s：%s。這張卡片不會再自動嘗試。"
	autoAskLimitedText   = "⚠️ 自動詢問已暫停\nTelegram 限制了這個帳號發訊（%s）。自動詢問已關閉，確認沒問題後到設定重新打開。"
	autoAskDigestHeader  = "🤖 自動詢問彙整（%s–%s）"
	autoAskDigestTotal   = "今天已代回 %d/%d 則"
	autoAskMaxStoredText = 4096
)

// AutoAskNotifier delivers a notice of automatic asking to the home; pause adds the button that pauses it, subjects are
// the reminder subjects of the Advice it is about.
type AutoAskNotifier interface {
	Notice(ctx context.Context, text string, pause bool, subjects []string)
}

// AutoAsker sends the reply draft of an advice the owner has left alone from the owner's account, in the chats that
// allow it, under the checks and limits of domain.AutoAskVerdict, domain.CheckAutoDraft and
// domain.AutoAskLimitReached. Every attempt is marked before it is made and none is retried.
type AutoAsker struct {
	Facts    domain.AutoAskRepository
	Advice   domain.AdviceRepository
	Outbound domain.OutboundRepository
	Counts   domain.AutoSendCounts
	Sender   userclient.Sender
	Store    *Store
	Settings settingsdomain.Repository
	// Now is the clock; time.Now in production.
	Now func() time.Time

	mutex sync.Mutex
	// lastHour is the start of the hour the digest was last due for; zero until the first tick.
	lastHour time.Time
}

// Tick does one step: the hourly digest when an hour has passed, then at most one automatic send. A failure of the
// digest is logged and does not stop the send.
func (asker *AutoAsker) Tick(ctx context.Context, config settingsdomain.Config, notifier AutoAskNotifier) error {
	asker.mutex.Lock()
	defer asker.mutex.Unlock()
	now := asker.Now()
	asker.digest(ctx, now, notifier)
	if !config.Features.AdviceAutoAsk {
		return nil
	}
	facts, err := asker.Facts.ListAutoAskFacts(ctx)
	if err != nil {
		return err
	}
	for _, fact := range facts {
		c := domain.AutoAskCase{FeatureOn: true, ChatAllowed: autoAskAllowed(config.Inbox, fact.Batch.SourceChatID), Now: now, Facts: fact}
		if domain.AutoAskVerdict(c) != "" {
			continue
		}
		if c.OwnerSpokeAt, c.AssistantLoop, c.OnlyUnaddressed, err = asker.chatSignals(fact, inGroupWhitelist(config.Inbox, fact.Batch.SourceChatID)); err != nil {
			return err
		}
		if domain.AutoAskVerdict(c) != "" {
			continue
		}
		limit, err := asker.limit(ctx, now, fact.Batch.SourceChatID)
		if err != nil {
			return err
		}
		switch limit {
		case "":
			return asker.ask(ctx, fact, notifier, now)
		case "chat_hour":
			continue
		default:
			return nil
		}
	}
	return nil
}

// autoAskAllowed is whether the whitelist entry of the chat allows automatic asking.
func autoAskAllowed(inbox settingsdomain.InboxConfig, chatID int64) bool {
	for _, entry := range append(append([]settingsdomain.InboxWhitelistEntry{}, inbox.DMWhitelist...), inbox.GroupWhitelist...) {
		if entry.ChatID == chatID {
			return entry.AllowAutoAsk
		}
	}
	return false
}

// inGroupWhitelist is whether the chat is a group of the whitelist.
func inGroupWhitelist(inbox settingsdomain.InboxConfig, chatID int64) bool {
	for _, entry := range inbox.GroupWhitelist {
		if entry.ChatID == chatID {
			return true
		}
	}
	return false
}

// chatSignals reads the captured chat: when the owner last spoke in it as themselves, whether an input of the advice
// starts with the prefix of an automatic send, and, for the advice of a group, whether none of the inbound messages it
// owns that the chat holds is addressed to the owner.
func (asker *AutoAsker) chatSignals(fact domain.AutoAskFacts, group bool) (spoke *time.Time, loop, onlyUnaddressed bool, err error) {
	records, err := asker.Store.Read(fact.Batch.SourceChatID)
	if err != nil {
		return nil, false, false, fmt.Errorf("read the chat of advice %d: %w", fact.Batch.ID, err)
	}
	inputs := map[int64]bool{}
	for _, id := range fact.InputIDs {
		inputs[id] = true
	}
	addressed := false
	for _, record := range records {
		at, parsed := time.Parse(time.RFC3339, record.Date)
		if record.Direction == domain.Out && parsed == nil && (spoke == nil || at.After(*spoke)) {
			latest := at
			spoke = &latest
		}
		if inputs[record.MessageID] && record.Text != nil && domain.FromAnAssistant(*record.Text) {
			loop = true
		}
		if inputs[record.MessageID] && record.Direction == domain.In && !record.Unaddressed() {
			addressed = true
		}
	}
	return spoke, loop, group && !addressed, nil
}

// limit names the limit that stops a send to the chat now; empty when none does.
func (asker *AutoAsker) limit(ctx context.Context, now time.Time, chatID int64) (string, error) {
	start := dayStart(now)
	today, err := asker.Counts.AutoSentBetween(ctx, start, start.AddDate(0, 0, 1))
	if err != nil {
		return "", err
	}
	inChat, err := asker.Counts.AutoSentInChatSince(ctx, chatID, now.Add(-time.Hour))
	if err != nil {
		return "", err
	}
	var last *time.Time
	if at, found, err := asker.Counts.LastAutoSentAt(ctx); err != nil {
		return "", err
	} else if found {
		last = &at
	}
	return domain.AutoAskLimitReached(now, today, inChat, last), nil
}

// dayStart is 00:00 of the Taiwan day of now.
func dayStart(now time.Time) time.Time {
	local := taipei.In(now)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, taipei.Location)
}

// ask makes the attempt for the current content of the advice: it marks the attempt, checks the reply draft and sends
// it. Whatever happens, the same content is not sent again.
func (asker *AutoAsker) ask(ctx context.Context, fact domain.AutoAskFacts, notifier AutoAskNotifier, now time.Time) error {
	batch := fact.Batch
	if err := asker.Facts.MarkAutoAskAttempt(ctx, batch.ID, domain.ContentFingerprint(batch.ResultJSON)); err != nil {
		return err
	}
	send := domain.NewOutbound{AdviceID: batch.ID, Origin: domain.OutboundAuto, Kind: domain.OutboundDraft, ChatID: batch.SourceChatID, ThreadKey: batch.SourceThreadKey}
	if source, owned, err := asker.Advice.LatestOwnedInbound(ctx, batch.ID); err != nil {
		return err
	} else if owned {
		send.ReplyToMessageID = &source.MessageID
	}
	draft := replyDraftOf(batch)
	if code := domain.CheckAutoDraft(draft); code != "" {
		return asker.reject(ctx, send, draft, code, notifier, now)
	}
	// the owner may have paused it since the settings of this tick were read
	stored, err := asker.Settings.Load(ctx)
	if err != nil {
		return err
	}
	if stored.State != settingsdomain.LoadStateLoaded || !stored.Config.Features.AdviceAutoAsk {
		return asker.reject(ctx, send, draft, "paused", nil, now)
	}
	send.Text = domain.AutoAskPrefix + draft
	return asker.send(ctx, send, batch, notifier, now)
}

// replyDraftOf is the reply draft of the advice, trimmed; empty when there is none to read.
func replyDraftOf(batch domain.AdviceBatch) string {
	var result struct {
		ReplyDraft string `json:"reply_draft"`
	}
	if batch.ResultJSON != nil {
		_ = json.Unmarshal([]byte(*batch.ResultJSON), &result)
	}
	return strings.TrimSpace(result.ReplyDraft)
}

// reject records the draft that was not sent and tells the owner once; notifier nil tells nobody.
func (asker *AutoAsker) reject(ctx context.Context, send domain.NewOutbound, text, code string, notifier AutoAskNotifier, now time.Time) error {
	send.Text = storedText(text)
	if err := asker.Outbound.Reject(ctx, send, code, now); err != nil {
		return err
	}
	slog.InfoContext(ctx, "an automatic send was not made", "advice", send.AdviceID, "code", code)
	if notifier != nil && code != "paused" {
		reason, known := domain.AutoDraftReason(code)
		if !known {
			reason = code
		}
		notifier.Notice(ctx, fmt.Sprintf(autoAskRejectedText, entityref.Format(entityref.Advice, send.AdviceID), reason), true,
			[]string{reminder.AdviceSubject(send.AdviceID)})
	}
	return nil
}

// storedText is the text of a rejected row: never empty, at most what a row may hold.
func storedText(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return "-"
	}
	if utf8.RuneCountInString(text) > autoAskMaxStoredText {
		return string([]rune(text)[:autoAskMaxStoredText])
	}
	return text
}

func (asker *AutoAsker) send(ctx context.Context, send domain.NewOutbound, batch domain.AdviceBatch, notifier AutoAskNotifier, now time.Time) error {
	id, _, err := asker.Outbound.Begin(ctx, send, now)
	if err != nil {
		return err
	}
	var topic *int
	if batch.SourceThreadKey != "" {
		var number int
		if _, scanErr := fmt.Sscanf(batch.SourceThreadKey, "%d", &number); scanErr == nil {
			topic = &number
		}
	}
	var replyTo int64
	if send.ReplyToMessageID != nil {
		replyTo = *send.ReplyToMessageID
	}
	messageID, sendErr := asker.Sender.SendText(context.WithoutCancel(ctx), batch.SourceChatID, topic, replyTo, send.Text)
	if sendErr == nil {
		if err := asker.Outbound.MarkSent(ctx, id, messageID); err != nil {
			slog.ErrorContext(ctx, "could not record an automatic question", "advice", batch.ID, "outbound", id, "error", err)
		}
		return nil
	}
	code, limited := domain.OutboundFailure(sendErr)
	slog.WarnContext(ctx, "an automatic question was not sent", "advice", batch.ID, "code", code)
	if err := asker.Outbound.MarkFailed(ctx, id, code); err != nil {
		slog.ErrorContext(ctx, "could not record a failed automatic question", "advice", batch.ID, "outbound", id, "error", err)
	}
	if limited {
		if err := asker.Pause(ctx); err != nil {
			slog.ErrorContext(ctx, "could not pause automatic asking", "error", err)
		}
		if notifier != nil {
			notifier.Notice(ctx, fmt.Sprintf(autoAskLimitedText, limitText(sendErr)), false, nil)
		}
		return nil
	}
	if notifier != nil {
		notifier.Notice(ctx, fmt.Sprintf(autoAskFailedText, entityref.Format(entityref.Advice, batch.ID), failureWords(code)), true,
			[]string{reminder.AdviceSubject(batch.ID)})
	}
	return nil
}

func limitText(err error) string {
	var wait *userclient.FloodWaitError
	if errors.As(err, &wait) {
		return fmt.Sprintf("要求暫緩 %d 秒", wait.Seconds)
	}
	return "PEER_FLOOD"
}

func failureWords(code string) string {
	if code == domain.OutboundCodeNotConnected {
		return "個人帳號未連線"
	}
	return "送出失敗"
}

// Pause turns automatic asking off in the stored settings; it does nothing when it is off already. It is what the pause
// button and a Telegram limit do.
func (asker *AutoAsker) Pause(ctx context.Context) error {
	stored, err := asker.Settings.Load(ctx)
	if err != nil {
		return fmt.Errorf("load the settings: %w", err)
	}
	if stored.State != settingsdomain.LoadStateLoaded || !stored.Config.Features.AdviceAutoAsk {
		return nil
	}
	config := stored.Config
	config.Features.AdviceAutoAsk = false
	if err := asker.Settings.Save(ctx, config); err != nil {
		return fmt.Errorf("save the settings: %w", err)
	}
	return nil
}

// PauseFrom is Pause for a press of the pause button: only the owner (chat.admin_id) may press it. It returns the answer to
// show; ok is false for a press that changed nothing because the presser is not the owner.
func (asker *AutoAsker) PauseFrom(ctx context.Context, presserID int64) (answer string, ok bool) {
	stored, err := asker.Settings.Load(ctx)
	if err != nil || stored.State != settingsdomain.LoadStateLoaded || presserID == 0 || presserID != stored.Config.Chat.AdminID {
		return "", false
	}
	if err := asker.Pause(ctx); err != nil {
		slog.ErrorContext(ctx, "could not pause automatic asking", "error", err)
		return "", false
	}
	return autoAskPausedAnswer, true
}

// digest sends the message of the hour that just ended when it holds automatic sends. The first tick of the process only
// notes the hour.
func (asker *AutoAsker) digest(ctx context.Context, now time.Time, notifier AutoAskNotifier) {
	local := taipei.In(now)
	hour := time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), 0, 0, 0, taipei.Location)
	previous := asker.lastHour
	asker.lastHour = hour
	if previous.IsZero() || !hour.After(previous) || notifier == nil {
		return
	}
	sends, err := asker.Counts.ListAutoSent(ctx, hour.Add(-time.Hour), hour)
	if err != nil || len(sends) == 0 {
		if err != nil {
			slog.WarnContext(ctx, "could not list the automatic sends of the last hour", "error", err)
		}
		return
	}
	lines := []string{fmt.Sprintf(autoAskDigestHeader, hour.Add(-time.Hour).Format("15:04"), hour.Format("15:04"))}
	var subjects []string
	for _, send := range sends {
		lines = append(lines, asker.digestLine(ctx, send))
		if send.AdviceID != nil {
			subjects = append(subjects, reminder.AdviceSubject(*send.AdviceID))
		}
	}
	start := dayStart(now)
	today, err := asker.Counts.AutoSentBetween(ctx, start, start.AddDate(0, 0, 1))
	if err == nil {
		lines = append(lines, "", fmt.Sprintf(autoAskDigestTotal, today, domain.AutoAskMaxPerDay))
	}
	notifier.Notice(ctx, strings.Join(lines, "\n"), true, subjects)
}

func (asker *AutoAsker) digestLine(ctx context.Context, send domain.OutboundRecord) string {
	chat, count := fmt.Sprintf("Chat %d", send.ChatID), 0
	// a draft may hold several lines; the digest gives each send one
	question := strings.Join(strings.Fields(strings.TrimPrefix(send.Text, domain.AutoAskPrefix)), " ")
	if send.AdviceID == nil {
		return fmt.Sprintf("• %s：%s", chat, question)
	}
	if batch, err := asker.Advice.Get(ctx, *send.AdviceID); err == nil && batch.SourceChatTitle != nil {
		chat = *batch.SourceChatTitle
	}
	if records, err := asker.Outbound.ListForAdvice(ctx, *send.AdviceID); err == nil {
		for _, record := range records {
			if record.Origin == domain.OutboundAuto && record.Status == domain.OutboundSent && record.ID <= send.ID {
				count++
			}
		}
	}
	return fmt.Sprintf("• %s：%s（建議 %s，%d/%d）", chat, question, entityref.Format(entityref.Advice, *send.AdviceID), count, domain.AutoAskMaxPerAdvice)
}
