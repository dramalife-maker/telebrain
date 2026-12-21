package inbox

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strconv"
	"sync"
	"time"

	domain "telebrain/domain/inbox"
	"telebrain/domain/reminder"
	settingsdomain "telebrain/domain/settings"
	reminders "telebrain/services/reminder"
	"telebrain/services/telegram"
)

// DefaultAdviceTick is how often the advice runs; the first run is at start.
const DefaultAdviceTick = 10 * time.Minute

const (
	adviceWindow    = 24 * time.Hour
	adviceRetention = 30 * 24 * time.Hour
	// noticeLimit is the longest text of a Telegram message.
	noticeLimit = 4096
	// delivery and analysis failures that have a fixed record in last_error.
	reasonNoResult      = "ready batch missing result_json"
	reasonBadResult     = "invalid persisted result_json"
	reasonHomeChanged   = "home destination changed"
	reasonNotWhitelist  = "source chat removed from whitelist"
	progressTextPattern = "建議 %s 有新進展：%s"
)

// AdviceChat is the part of the bot the advice sends through; *telegram.Client implements it.
type AdviceChat interface {
	SendInlineKeyboard(ctx context.Context, chatID int64, threadID *int64, text string, keyboard telegram.InlineKeyboardMarkup) (int64, error)
	EditMessageText(ctx context.Context, chatID, messageID int64, text string, keyboard telegram.InlineKeyboardMarkup) error
	EditReplyMarkup(ctx context.Context, chatID, messageID int64, keyboard telegram.InlineKeyboardMarkup) error
	SendReply(ctx context.Context, chatID int64, threadID *int64, replyTo int64, text string) (int64, error)
}

// TopicLookup finds the title of a forum topic through the user client; found is false when it cannot be named.
type TopicLookup interface {
	TopicTitle(ctx context.Context, chatID int64, topicID int) (title string, found bool)
}

// ChatTitles finds the title of a chat through the user client; found is false when it cannot be named.
type ChatTitles interface {
	ChatTitle(chatID int64) (title string, found bool)
}

// AdviceRunner is the proactive advice of the inbox: it selects the unanswered inbound messages of the whitelisted
// chats, has them analyzed, delivers the suggestions to the home, and re-evaluates delivered suggestions when new
// messages arrive. One Tick does every stage once.
type AdviceRunner struct {
	Repo     domain.AdviceRepository
	Store    *Store
	Analyzer AdviceAnalyzer
	// Screener judges the unaddressed group messages; nil judges none, and then none of them becomes an anchor.
	Screener Screener
	// Screens keeps the verdicts of the screening; nil keeps none, and then no unaddressed group message is eligible.
	Screens domain.ScreenRepository
	// Gate says whether the inbox is active.
	Gate Gate
	// Topics names the topic of a batch that has no topic title when it is delivered; nil leaves the label as it is.
	Topics TopicLookup
	// Chats names the source chat of a batch that has no chat title when it is delivered; nil leaves the label as it is.
	Chats ChatTitles
	// Photos keeps the photos of the advice; nil analyzes text only.
	Photos *PhotoStore
	// Account downloads those photos; nil downloads none.
	Account domain.PhotoDownloader
	// Outbound holds the sends from the owner's account; Recover fails the ones an earlier process left pending. nil
	// recovers none.
	Outbound domain.OutboundRepository
	// Todos makes the commitment a re-evaluation found into a todo; nil makes none.
	Todos TodoCreator
	// AutoAsk asks the questions of automatic asking at the end of a tick; nil asks none.
	AutoAsk *AutoAsker
	// OwnerHabits are the habits the analysis and the re-evaluations follow; nil gives none.
	OwnerHabits *OwnerHabits
	// Reminders keeps the notices to the home inside the reminder hours and records their subjects; nil sends at any
	// hour and records nothing.
	Reminders *reminders.Delivery
	// Now is the clock; time.Now in production.
	Now func() time.Time

	// counterpartFailures counts the failed checks of counterpart messages by advice and messages; only Tick uses it.
	counterpartFailures map[string]int
	// screenFailures counts the unreadable screening answers by chat, topic and first message; only Tick uses it.
	screenFailures map[string]int
	// screenUnanswered holds the topics ("chat/thread") whose last screening turn ended without an answer; only Tick
	// uses it.
	screenUnanswered map[string]bool

	mutex sync.Mutex
	chat  AdviceChat
	// attached guards noticeChat, the chat for the writes that do not run inside a tick.
	attached   sync.Mutex
	noticeChat AdviceChat
	// delivering is held from the moment a notice is sent until the delivery is recorded.
	delivering sync.Mutex
	// drafts are the nudge drafts offered in Telegram.
	drafts TrackingDrafts
}

// AwaitDelivery returns once no notice is between its send and the record of its delivery; a reply to a notice must not
// look for the advice before that.
func (runner *AdviceRunner) AwaitDelivery() {
	runner.delivering.Lock()
	runner.delivering.Unlock() //nolint:staticcheck // waits for the delivery in flight, and holds nothing
}

// Attach sets the bot the advice delivers through and returns the function that takes it away. Without a bot a tick
// analyzes and re-evaluates but delivers and edits nothing.
func (runner *AdviceRunner) Attach(chat AdviceChat) (detach func()) {
	runner.setChat(chat)
	return func() { runner.setChat(nil) }
}

func (runner *AdviceRunner) setChat(chat AdviceChat) {
	runner.mutex.Lock()
	defer runner.mutex.Unlock()
	runner.chat = chat
	runner.attached.Lock()
	defer runner.attached.Unlock()
	runner.noticeChat = chat
}

// Recover makes the batches whose attempt an earlier process reserved due again: nothing is in flight when a process
// starts, so a reservation left by one is not a lease any more. The attempts stay counted.
func (runner *AdviceRunner) Recover(ctx context.Context) {
	runner.mutex.Lock()
	defer runner.mutex.Unlock()
	if runner.Outbound != nil {
		failed, err := runner.Outbound.FailStalePending(ctx, runner.Now().Add(-domain.OutboundStaleAfter))
		if err != nil {
			slog.ErrorContext(ctx, "could not end the pending sends of the previous run", "error", err)
		} else if failed > 0 {
			slog.InfoContext(ctx, "ended the pending sends of the previous run", "sends", failed)
		}
	}
	released, err := runner.Repo.ReleaseReservations(ctx, runner.Now())
	if err != nil {
		slog.ErrorContext(ctx, "could not release the advice reservations of the previous run", "error", err)
		return
	}
	if released > 0 {
		slog.InfoContext(ctx, "released the advice reservations of the previous run", "batches", released)
	}
}

// adviceSetup is what one tick reads from the configuration.
type adviceSetup struct {
	homeChatID   int64
	homeThreadID *int64
	whitelist    []int64
	inbox        settingsdomain.InboxConfig
	// open is whether the reminder hours are open at the tick.
	open bool
}

func setupOf(config settingsdomain.Config) adviceSetup {
	setup := adviceSetup{homeChatID: config.Chat.GroupID, homeThreadID: config.Chat.HomeThreadID, inbox: config.Inbox, open: true}
	for _, entry := range config.Inbox.DMWhitelist {
		setup.whitelist = append(setup.whitelist, entry.ChatID)
	}
	for _, entry := range config.Inbox.GroupWhitelist {
		setup.whitelist = append(setup.whitelist, entry.ChatID)
	}
	slices.Sort(setup.whitelist)
	setup.whitelist = slices.Compact(setup.whitelist)
	return setup
}

// Tick does the stages once for config: it expires and prunes batches, screens unaddressed group messages in at most 3
// turns, analyzes at most 3 batches, delivers at most 3 ready batches, and re-evaluates at most 3 delivered suggestions. It returns how many suggestions it delivered; it does
// nothing unless advice is enabled and the inbox is active.
func (runner *AdviceRunner) Tick(ctx context.Context, config settingsdomain.Config) (int, error) {
	runner.mutex.Lock()
	defer runner.mutex.Unlock()
	setup := setupOf(config)
	now := runner.Now()
	setup.open = runner.Reminders.Open(config, now)
	runner.releaseHeld(ctx, setup, now)
	if !config.Inbox.AdviceEnabled || !runner.Gate.Active(config.Inbox) {
		return 0, nil
	}
	rule := domain.AdviceExpiry{CreatedBefore: now.Add(-adviceWindow), HomeChatID: setup.homeChatID, HomeThreadID: setup.homeThreadID, WhitelistedChats: setup.whitelist}
	if _, err := runner.Repo.ExpireStale(ctx, rule, now); err != nil {
		return 0, err
	}
	if _, err := runner.Repo.Prune(ctx, now.Add(-adviceRetention)); err != nil {
		return 0, err
	}
	runner.prunePhotos(ctx)
	if err := runner.screen(ctx, setup.whitelist, now); err != nil {
		return 0, err
	}
	if err := runner.analyze(ctx, setup, now); err != nil {
		return 0, err
	}
	delivered, err := runner.deliver(ctx, setup, now)
	if err != nil {
		return delivered, err
	}
	if err := runner.reevaluate(ctx, setup.whitelist, now); err != nil {
		return delivered, err
	}
	if err := runner.remindTracking(ctx, setup, now); err != nil {
		return delivered, err
	}
	if runner.AutoAsk != nil {
		// a failure of automatic asking is its own: it does not fail the advice tick
		if err := runner.AutoAsk.Tick(ctx, config, autoAskNotice{runner: runner, setup: setup}); err != nil {
			slog.ErrorContext(ctx, "automatic asking failed", "error", err)
		}
	}
	return delivered, nil
}

// autoAskNotice sends the notices of automatic asking to the home through the bot the runner is attached to; without a
// bot there is nobody to tell.
type autoAskNotice struct {
	runner *AdviceRunner
	setup  adviceSetup
}

// Notice implements AutoAskNotifier. Outside the reminder hours the notice is held for the opening.
func (notice autoAskNotice) Notice(ctx context.Context, text string, pause bool, subjects []string) {
	chat := notice.runner.chat
	if chat == nil {
		return
	}
	now := notice.runner.Now()
	if !notice.setup.open {
		if err := notice.runner.Reminders.Hold(ctx, reminder.AutoAsk, subjects, text, pause, now); err != nil {
			slog.WarnContext(ctx, "could not hold a notice of automatic asking", "error", err)
		}
		return
	}
	if _, err := chat.SendInlineKeyboard(ctx, notice.setup.homeChatID, notice.setup.homeThreadID, text, autoAskKeyboard(pause)); err != nil {
		slog.WarnContext(ctx, "could not send a notice of automatic asking", "error", err)
		return
	}
	notice.runner.Reminders.Record(ctx, reminder.AutoAsk, subjects, now)
}

// autoAskKeyboard is the keyboard of a notice of automatic asking: the pause button, or none.
func autoAskKeyboard(pause bool) telegram.InlineKeyboardMarkup {
	keyboard := telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{}}
	if pause {
		keyboard.InlineKeyboard = [][]telegram.InlineKeyboardButton{{{Text: "⏸ 暫停自動詢問", CallbackData: PauseAutoAskData}}}
	}
	return keyboard
}

// releaseHeld sends the notices held outside the reminder hours once they are open and a bot is attached; a failure is
// logged and they wait for the next tick.
func (runner *AdviceRunner) releaseHeld(ctx context.Context, setup adviceSetup, now time.Time) {
	if !setup.open || runner.chat == nil || setup.homeChatID == 0 {
		return
	}
	err := runner.Reminders.Release(ctx, noticeLimit, now, func(ctx context.Context, text string, pause bool) error {
		_, err := runner.chat.SendInlineKeyboard(ctx, setup.homeChatID, setup.homeThreadID, text, autoAskKeyboard(pause))
		return err
	})
	if err != nil {
		slog.WarnContext(ctx, "could not send the notices held outside the reminder hours", "error", err)
	}
}

// analyze runs the analysis stage: the due batches first, then new batches while the budget of the tick lasts.
func (runner *AdviceRunner) analyze(ctx context.Context, setup adviceSetup, now time.Time) error {
	due, err := runner.Repo.LoadDueAnalysis(ctx, now, domain.MaxBatchesPerTick)
	if err != nil {
		return err
	}
	if budget := domain.MaxBatchesPerTick - len(due); budget > 0 {
		created, err := runner.createBatches(ctx, setup, now, budget)
		if err != nil {
			return err
		}
		due = append(due, created...)
	}
	for _, batch := range due {
		if !slices.Contains(setup.whitelist, batch.SourceChatID) {
			if _, err := runner.Repo.Expire(ctx, batch.ID, reasonNotWhitelist, now); err != nil {
				return err
			}
			continue
		}
		if err := runner.analyzeBatch(ctx, batch, autoAskAllowed(setup.inbox, batch.SourceChatID), now); err != nil {
			return err
		}
	}
	return nil
}

func (runner *AdviceRunner) createBatches(ctx context.Context, setup adviceSetup, now time.Time, budget int) ([]domain.AdviceBatch, error) {
	selected, err := runner.selectBatches(ctx, setup.whitelist, now, budget)
	if err != nil {
		return nil, err
	}
	var created []domain.AdviceBatch
	for _, found := range selected {
		found.HomeChatID, found.HomeThreadID = setup.homeChatID, setup.homeThreadID
		id, isNew, err := runner.Repo.CreateBatch(ctx, found, now)
		if err != nil {
			return nil, err
		}
		if !isNew {
			continue
		}
		if err := runner.Repo.SetSourceTitles(ctx, id, found.ChatTitle, found.ThreadTitle, now); err != nil {
			return nil, err
		}
		batch, err := runner.Repo.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		created = append(created, batch)
	}
	return created, nil
}

// analyzeBatch reserves an attempt, has the snapshot analyzed and records the outcome. A write whose precondition no
// longer holds, such as the batch having expired during the analysis, changes nothing. With ownChatOnly, because the
// reply draft of the batch may be sent automatically, the analysis is told of suggestions of its source chat only.
func (runner *AdviceRunner) analyzeBatch(ctx context.Context, batch domain.AdviceBatch, ownChatOnly bool, now time.Time) error {
	reserved, err := runner.Repo.ReserveAnalysis(ctx, batch.ID, now, domain.MaxAttempts, domain.RetryDelay)
	if err != nil || !reserved {
		return err
	}
	var onlyChat *int64
	if ownChatOnly {
		onlyChat = &batch.SourceChatID
	}
	open, err := runner.Repo.ListOpenSuggestions(ctx, now, onlyChat)
	if err != nil {
		return err
	}
	// a duplicate may name an open suggestion only, never a dismissed one
	allowed := make(map[int64]struct{}, len(open))
	for _, suggestion := range open {
		allowed[suggestion.ID] = struct{}{}
	}
	skipped, err := runner.Repo.ListRecentlyDismissed(ctx, now, onlyChat)
	if err != nil {
		return err
	}
	photos, unavailable := runner.batchPhotos(ctx, batch, now)
	// the reservation counted this attempt; before the last one the batch is left to its next attempt, and the last one
	// goes on without the photos
	if unavailable != nil && batch.AnalysisAttempts+1 < domain.MaxAttempts {
		slog.InfoContext(ctx, "inbox advice analysis waits for the photos", "batch", batch.ID, "error", unavailable)
		return nil
	}
	raw, err := runner.Analyzer.Analyze(ctx, batch.InputSnapshot, open, skipped, photos, runner.OwnerHabits.For(ctx, batch.SourceChatID)...)
	var parsed domain.AdviceAnalysisResult
	if err == nil {
		parsed, err = domain.ParseAndValidateAdvice(raw, allowed)
	}
	if err != nil {
		return runner.failAnalysis(ctx, batch.ID, err)
	}
	warnTrimmed(ctx, batch.ID, parsed)
	if parsed.Decision == domain.DecisionDuplicate {
		slog.InfoContext(ctx, "inbox advice analysis marked the batch as a duplicate of an open suggestion", "batch", batch.ID, "duplicate_of", parsed.DuplicateOf)
	}
	if parsed.Decision != domain.DecisionSuggest {
		_, err = runner.Repo.RecordSkip(ctx, batch.ID, runner.Now())
		return err
	}
	if parsed.Memo != nil && parsed.Memo.Tag == "" {
		parsed.Memo.Tag = runner.withTopicTitle(ctx, runner.withChatTitle(ctx, batch, now), now).MemoTag()
	}
	if ownChatOnly {
		parsed.OwnChatDraft = domain.OwnChatDraftValue
	}
	if parsed.Kind == domain.KindTrack && parsed.Tracking != nil {
		started := parsed.Tracking.Started(now, runner.counterparts(ctx, batch, nil))
		parsed.Tracking = &started
	}
	encoded, err := parsed.JSON()
	if err != nil {
		return runner.failAnalysis(ctx, batch.ID, err)
	}
	_, err = runner.Repo.RecordSuccess(ctx, batch.ID, string(encoded), runner.Now())
	return err
}

// warnTrimmed logs each list of a parsed result that was cut to its item limit: the batch, the list and its original
// number of items, never the items.
func warnTrimmed(ctx context.Context, batch int64, result domain.AdviceAnalysisResult) {
	for _, list := range result.Trimmed {
		slog.WarnContext(ctx, "inbox advice result list trimmed", "batch", batch, "list", list.Name, "items", list.Count)
	}
}

func (runner *AdviceRunner) failAnalysis(ctx context.Context, id int64, cause error) error {
	recorded, err := runner.Repo.RecordAnalysisFailure(ctx, id, cause.Error(), domain.MaxAttempts, runner.Now())
	if err == nil && recorded {
		slog.WarnContext(ctx, "inbox advice analysis failed", "batch", id, "error", cause)
	}
	return err
}

// deliver sends at most 3 ready batches to the home, one after the other; outside the reminder hours it sends none,
// and they wait, oldest first, for the opening.
func (runner *AdviceRunner) deliver(ctx context.Context, setup adviceSetup, now time.Time) (int, error) {
	if !setup.open {
		return 0, nil
	}
	ready, err := runner.Repo.LoadDueDelivery(ctx, now, domain.MaxBatchesPerTick)
	if err != nil {
		return 0, err
	}
	delivered := 0
	for _, batch := range ready {
		sent, err := runner.deliverBatch(ctx, setup, batch, now)
		if err != nil {
			return delivered, err
		}
		if sent {
			delivered++
		}
	}
	return delivered, nil
}

// withChatTitle gives a batch without a chat title the title the user client reports for its source chat, and stores
// it; a title that cannot be found leaves the batch as it is.
func (runner *AdviceRunner) withChatTitle(ctx context.Context, batch domain.AdviceBatch, now time.Time) domain.AdviceBatch {
	if runner.Chats == nil {
		return batch
	}
	if _, named := domain.DisplayTitle(batch.SourceChatTitle); named {
		return batch
	}
	title, found := runner.Chats.ChatTitle(batch.SourceChatID)
	if !found {
		return batch
	}
	if err := runner.Repo.SetSourceTitles(ctx, batch.ID, &title, nil, now); err != nil {
		slog.WarnContext(ctx, "could not store the chat title of an advice", "batch", batch.ID, "error", err)
	}
	batch.SourceChatTitle = &title
	return batch
}

// withTopicTitle gives a batch of a topic without a title the title the user client reports, and stores it; a title that
// cannot be found leaves the batch as it is.
func (runner *AdviceRunner) withTopicTitle(ctx context.Context, batch domain.AdviceBatch, now time.Time) domain.AdviceBatch {
	if runner.Topics == nil || batch.SourceThreadKey == "" {
		return batch
	}
	if _, named := domain.DisplayTitle(batch.SourceThreadTitle); named {
		return batch
	}
	topicID, err := strconv.Atoi(batch.SourceThreadKey)
	if err != nil {
		return batch
	}
	title, found := runner.Topics.TopicTitle(ctx, batch.SourceChatID, topicID)
	if !found {
		return batch
	}
	if err := runner.Repo.SetSourceTitles(ctx, batch.ID, nil, &title, now); err != nil {
		slog.WarnContext(ctx, "could not store the topic title of an advice", "batch", batch.ID, "error", err)
	}
	batch.SourceThreadTitle = &title
	return batch
}

func sameHomeThread(left, right *int64) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

func (runner *AdviceRunner) deliverBatch(ctx context.Context, setup adviceSetup, batch domain.AdviceBatch, now time.Time) (bool, error) {
	expire := func(reason string) (bool, error) {
		_, err := runner.Repo.Expire(ctx, batch.ID, reason, now)
		return false, err
	}
	switch {
	case batch.HomeChatID != setup.homeChatID || !sameHomeThread(batch.HomeThreadID, setup.homeThreadID):
		return expire(reasonHomeChanged)
	case !slices.Contains(setup.whitelist, batch.SourceChatID):
		return expire(reasonNotWhitelist)
	case batch.ResultJSON == nil:
		return expire(reasonNoResult)
	}
	var suggestion domain.AdviceAnalysisResult
	if err := json.Unmarshal([]byte(*batch.ResultJSON), &suggestion); err != nil {
		return expire(reasonBadResult)
	}
	if runner.chat == nil {
		return false, nil
	}
	batch = runner.withChatTitle(ctx, batch, now)
	batch = runner.withTopicTitle(ctx, batch, now)
	reserved, err := runner.Repo.ReserveDelivery(ctx, batch.ID, now, domain.MaxAttempts, domain.RetryDelay)
	if err != nil || !reserved {
		return false, err
	}
	runner.delivering.Lock()
	defer runner.delivering.Unlock()
	text := domain.FormatInboxAdviceNotification(batch, suggestion, noticeLimit)
	messageID, err := runner.chat.SendInlineKeyboard(ctx, batch.HomeChatID, batch.HomeThreadID, text, adviceKeyboard(batch))
	if err != nil {
		slog.WarnContext(ctx, "inbox advice delivery failed", "batch", batch.ID, "error", err)
		_, recordErr := runner.Repo.RecordDeliveryFailure(ctx, batch.ID, err.Error(), domain.MaxAttempts, runner.Now())
		return false, recordErr
	}
	var remindAt *time.Time
	if suggestion.Kind == domain.KindTrack && suggestion.Tracking != nil {
		since, known := suggestion.Tracking.SinceTime()
		if !known {
			since = now
		}
		first := suggestion.Tracking.FirstRemind(since)
		remindAt = &first
	}
	recorded, err := runner.Repo.RecordDeliverySuccess(ctx, batch.ID, messageID, remindAt, runner.Now())
	runner.Reminders.Record(ctx, reminder.Advice, []string{reminder.AdviceSubject(batch.ID)}, runner.Now())
	return recorded, err
}

// selectedGroup is a topic with unassigned inbound messages and all its messages of the window.
type selectedGroup struct {
	chatID    int64
	threadKey string
	anchors   []domain.Record
	records   []domain.Record
}

// selectBatches picks up to max topics with unassigned inbound messages, the oldest anchor first, and builds the
// snapshot of each: the anchors first and then the latest other messages while the budget of characters lasts.
func (runner *AdviceRunner) selectBatches(ctx context.Context, whitelist []int64, now time.Time, max int) ([]domain.NewAdviceBatch, error) {
	if max <= 0 || len(whitelist) == 0 {
		return nil, nil
	}
	window, err := runner.Store.Window(now.Add(-adviceWindow), now)
	if err != nil {
		return nil, err
	}
	verdicts, err := runner.verdicts(ctx, now)
	if err != nil {
		return nil, err
	}
	type topic struct {
		chatID    int64
		threadKey string
	}
	grouped := map[topic][]domain.Record{}
	var topics []topic
	for _, record := range window {
		if !slices.Contains(whitelist, record.ChatID) {
			continue
		}
		key := topic{chatID: record.ChatID, threadKey: record.ThreadKey()}
		if _, seen := grouped[key]; !seen {
			topics = append(topics, key)
		}
		grouped[key] = append(grouped[key], record)
	}
	var groups []selectedGroup
	for _, key := range topics {
		records := grouped[key]
		slices.SortStableFunc(records, compareRecordOrder)
		anchors, err := runner.unassigned(ctx, key.chatID, key.threadKey, records, verdicts, now)
		if err != nil {
			return nil, err
		}
		if len(anchors) > 0 {
			groups = append(groups, selectedGroup{chatID: key.chatID, threadKey: key.threadKey, anchors: anchors, records: records})
		}
	}
	slices.SortStableFunc(groups, func(left, right selectedGroup) int { return cmp.Compare(left.anchors[0].Date, right.anchors[0].Date) })
	var selected []domain.NewAdviceBatch
	for _, group := range groups[:min(max, len(groups))] {
		if batch, found := buildSnapshot(group); found {
			selected = append(selected, batch)
		}
	}
	return selected, nil
}

func compareRecordOrder(left, right domain.Record) int {
	if byDate := cmp.Compare(left.Date, right.Date); byDate != 0 {
		return byDate
	}
	return cmp.Compare(left.MessageID, right.MessageID)
}

// unassigned returns the first 20 inbound messages of a topic that no batch owns and that the screening lets through
// (domain.Eligible under verdicts); none while the topic has an unsent batch or a group of delivered suggestions, which
// hold new messages themselves.
func (runner *AdviceRunner) unassigned(ctx context.Context, chatID int64, threadKey string, records []domain.Record, verdicts map[domain.ScreenKey]bool, now time.Time) ([]domain.Record, error) {
	if unsent, err := runner.Repo.TopicHasUnsent(ctx, chatID, threadKey); err != nil || unsent {
		return nil, err
	}
	group, err := runner.Repo.ListTopicGroup(ctx, chatID, threadKey, now)
	if err != nil || len(group) > 0 {
		return nil, err
	}
	assigned, err := runner.Repo.AssignedMessageIDs(ctx, chatID, threadKey)
	if err != nil {
		return nil, err
	}
	var anchors []domain.Record
	for _, record := range records {
		if _, owned := assigned[record.MessageID]; record.Direction == domain.In && !owned && record.Analyzable() && domain.Eligible(record, verdicts) {
			anchors = append(anchors, record)
		}
	}
	return anchors[:min(len(anchors), domain.MaxInboundPerBatch)], nil
}

func buildSnapshot(group selectedGroup) (domain.NewAdviceBatch, bool) {
	isAnchor := map[int64]bool{}
	for _, anchor := range group.anchors {
		isAnchor[anchor.MessageID] = true
	}
	remaining := domain.MaxSerializedChars
	type line struct {
		record domain.Record
		text   string
	}
	var lines []line
	batch := domain.NewAdviceBatch{SourceChatID: group.chatID, SourceThreadKey: group.threadKey}
	senders := domain.InboundSenders(group.records)
	for index, anchor := range group.anchors {
		quota := remaining / (len(group.anchors) - index)
		text, fits := anchor.BoundedLine(max(quota-1, 0), senders...)
		if !fits {
			continue
		}
		remaining = max(remaining-(len([]rune(text))+1), 0)
		batch.SnapshotMaxMessageID = max(batch.SnapshotMaxMessageID, anchor.MessageID)
		lines = append(lines, line{anchor, text})
		batch.Sources = append(batch.Sources, anchor.SourceRef())
	}
	if len(batch.Sources) == 0 {
		return domain.NewAdviceBatch{}, false
	}
	context := 0
	for index := len(group.records) - 1; index >= 0 && context < domain.MaxContextPerBatch; index-- {
		record := group.records[index]
		if isAnchor[record.MessageID] {
			continue
		}
		context++
		if text, fits := record.BoundedLine(max(remaining-1, 0), senders...); fits {
			remaining = max(remaining-(len([]rune(text))+1), 0)
			batch.SnapshotMaxMessageID = max(batch.SnapshotMaxMessageID, record.MessageID)
			lines = append(lines, line{record, text})
		}
	}
	slices.SortStableFunc(lines, func(left, right line) int { return compareRecordOrder(left.record, right.record) })
	texts := make([]string, 0, len(lines))
	for _, entry := range lines {
		texts = append(texts, entry.text)
	}
	batch.InputSnapshot = joinLines(texts)
	for index := len(group.records) - 1; index >= 0 && batch.ChatTitle == nil; index-- {
		if title, ok := domain.DisplayTitle(group.records[index].ChatTitle); ok {
			batch.ChatTitle = &title
		}
	}
	for index := len(group.records) - 1; index >= 0 && batch.ThreadTitle == nil; index-- {
		if title, ok := domain.DisplayTitle(group.records[index].ThreadTitle); ok {
			batch.ThreadTitle = &title
		}
	}
	return batch, true
}

func joinLines(lines []string) string {
	text := ""
	for index, line := range lines {
		if index > 0 {
			text += "\n"
		}
		text += line
	}
	return text
}

// adviceKeyboard is the keyboard under the notice of a delivered advice; none once it is dismissed or resolved.
func adviceKeyboard(batch domain.AdviceBatch) telegram.InlineKeyboardMarkup {
	var label *string
	if batch.HasTodo() {
		text := domain.TodoLabel(batch.TodoIDs)
		label = &text
	}
	return adviceKeyboardOf(batch.ID, label, batch.DismissedAt != nil || batch.ResolvedAt != nil)
}

// InboxActive reports whether the inbox is active for config.
func (runner *AdviceRunner) InboxActive(config settingsdomain.InboxConfig) bool {
	return runner.Gate.Active(config)
}
