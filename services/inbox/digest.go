package inbox

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"
	"unicode/utf8"

	domain "telebrain/domain/inbox"
	"telebrain/domain/reminder"
	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/untrusted"
	reminders "telebrain/services/reminder"

	"pkg/taipei"
)

// Classifier says of each message whether it is a request or a task, in the order of records.
type Classifier interface {
	Classify(ctx context.Context, records []domain.Record) ([]Classification, error)
}

// Classification is whether a message is a request or a task, and for one that is, what there is to do in a short
// title; "" when it gave none.
type Classification struct {
	IsTask bool
	Title  string
}

// Limits of one classifier turn: at most this many messages, and no more message text than this many characters
// unless one message alone is longer.
const (
	MaxClassifyBatch = 20
	maxClassifyChars = 12000
	// summaryTextLimit is the longest text of the content summaries, the limit of a Telegram message.
	summaryTextLimit = 4096
)

// Titles resolves the display names of chats and topics the captured messages did not carry.
type Titles interface {
	ChatTitle(chatID int64) (string, bool)
	ThreadTitle(chatID int64, threadID string) (string, bool)
}

// SurfacedSources lists the messages that a ready or sent advice owns.
type SurfacedSources interface {
	SurfacedSources(ctx context.Context) (map[domain.SourceRef]struct{}, error)
}

// Confirmer sends the confirmation list of a digest to the bot home.
type Confirmer interface {
	Send(ctx context.Context, list domain.ConfirmList) error
}

// Outcome is how a digest run ended.
type Outcome int

// Outcomes of a digest run.
const (
	// Ran is a run that was analyzed and recorded, even when it found nothing.
	Ran Outcome = iota
	// AnalysisFailed is a run the classifier failed: nothing was recorded and the window stays open.
	AnalysisFailed
)

// Texts of RunNow.
const (
	textNotConfigured = "Inbox digest 尚未設定：請先在設定頁完成首次儲存。"
	textSkipped       = "Inbox digest 已跳過：無有效 user-client session 或未啟用。"
)

// Digest runs the inbox digest: it reads the messages of a window, resolves names, picks the unreplied requests,
// writes the thread summaries, records the candidates with the new watermark, and only then sends the confirmation list.
type Digest struct {
	Store      *Store
	Root       Root
	Candidates domain.CandidateRepository
	Processed  domain.ProcessedRepository
	State      domain.DigestStateRepository
	Settings   settingsdomain.Repository
	Classifier Classifier
	// Summarizer writes the content summary of the group topics into the summaries; nil writes none.
	Summarizer TopicSummarizer
	// Surfaced lists the sources a suggestion owns; the digest does not make them candidates. Nil means none.
	Surfaced SurfacedSources
	Titles   Titles
	Confirm  Confirmer
	// Notify tells the bot home that the analysis failed.
	Notify func(ctx context.Context, text string) error
	// Tell sends one text of the content summaries to the owner; nil sends none.
	Tell func(ctx context.Context, text string) error
	// Gate says whether the inbox is active.
	Gate Gate
	// Reminders keeps the scheduled digests inside the reminder hours and records the subjects of the lists; nil runs
	// at any hour and records nothing.
	Reminders *reminders.Delivery
	// Now is the clock; time.Now in production.
	Now func() time.Time

	mutex sync.Mutex
	names nameCache
	// classified is what the classifier said about messages since the last recorded run, by source.
	classified map[domain.SourceRef]Classification
	// contents are the content summaries written since the last recorded run, by period and topic.
	contents map[contentKey][]string
}

// TopicSummarizer runs the content summary turn of a group topic and returns the raw answer of the agent.
type TopicSummarizer interface {
	// SummarizeTopic answers the prompt from domain.BuildTopicSummaryPrompt.
	SummarizeTopic(ctx context.Context, prompt string) (string, error)
}

// contentKey names the content summary of one topic in one period.
type contentKey struct {
	period string
	topic  threadKey
}

// Gate decides whether the inbox is active for a configuration: the user client is configured, and its session can be
// reopened or the test feed stands in for it.
type Gate struct {
	Sessions     SessionChecker
	SessionPath  string
	FeedOverride bool
}

// Active reports whether the inbox runs for config.
func (gate Gate) Active(config settingsdomain.InboxConfig) bool {
	return domain.Active(config.UserClientConfigured, !gate.FeedOverride && gate.Sessions.Valid(gate.SessionPath), gate.FeedOverride)
}

// Attach sets where the confirmation lists, the failure notices and the content summaries go and returns the function
// that takes them away again. Without a confirmer a run still records its candidates, and sends nothing; a nil tell
// sends no content summaries.
func (digest *Digest) Attach(confirm Confirmer, notify, tell func(ctx context.Context, text string) error) (detach func()) {
	digest.mutex.Lock()
	defer digest.mutex.Unlock()
	digest.Confirm, digest.Notify, digest.Tell = confirm, notify, tell
	return func() {
		digest.mutex.Lock()
		defer digest.mutex.Unlock()
		digest.Confirm, digest.Notify, digest.Tell = nil, nil, nil
	}
}

// Tick runs the digest when a slot of the configured times is due and the reminder hours are open; a slot due outside
// them waits for the opening.
func (digest *Digest) Tick(ctx context.Context) error {
	digest.mutex.Lock()
	defer digest.mutex.Unlock()
	result, err := digest.Settings.Load(ctx)
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}
	if result.State != settingsdomain.LoadStateLoaded {
		return nil
	}
	config := result.Config
	now := digest.Now()
	if !digest.Gate.Active(config.Inbox) || !digest.Reminders.Open(config, now) {
		return nil
	}
	last, err := digest.State.LastEnd(ctx)
	if err != nil {
		return err
	}
	window, err := domain.DueWindow(now, config.Inbox.DigestTimes, last, func(moment time.Time) bool { return !reminder.Open(config, moment) })
	if err != nil {
		return fmt.Errorf("compute the digest window: %w", err)
	}
	if window == nil {
		return nil
	}
	_, err = digest.run(ctx, *window, config)
	return err
}

// RunNow runs a digest now whether or not a slot is due and reports the result as the text of the MCP tool.
func (digest *Digest) RunNow(ctx context.Context) string {
	digest.mutex.Lock()
	defer digest.mutex.Unlock()
	result, err := digest.Settings.Load(ctx)
	switch {
	case err != nil:
		return "錯誤：" + err.Error()
	case result.State == settingsdomain.LoadStateEmpty:
		return textNotConfigured
	case result.State == settingsdomain.LoadStateInvalid:
		return "錯誤：設定無法讀取：" + result.Reason
	}
	config := result.Config
	if !digest.Gate.Active(config.Inbox) {
		return textSkipped
	}
	last, err := digest.State.LastEnd(ctx)
	if err != nil {
		return "錯誤：" + err.Error()
	}
	window, err := domain.ForceWindow(digest.Now(), config.Inbox.DigestTimes, last)
	if err != nil {
		return "錯誤：強制視窗建立失敗：" + err.Error()
	}
	outcome, err := digest.run(ctx, window, config)
	switch {
	case err != nil:
		return "錯誤：" + err.Error()
	case outcome == AnalysisFailed:
		return "AnalysisFailed period_id=" + window.PeriodID
	default:
		return "Ran period_id=" + window.PeriodID
	}
}

// Retain deletes what the retention settings no longer keep: raw rows of the chat files, summaries and the processed
// candidates.
func (digest *Digest) Retain(ctx context.Context) error {
	digest.mutex.Lock()
	defer digest.mutex.Unlock()
	result, err := digest.Settings.Load(ctx)
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}
	if result.State != settingsdomain.LoadStateLoaded || !digest.Gate.Active(result.Config.Inbox) {
		return nil
	}
	return digest.retain(ctx, result.Config.Inbox)
}

func (digest *Digest) retain(ctx context.Context, config settingsdomain.InboxConfig) error {
	now := digest.Now()
	rawCutoff := now.AddDate(0, 0, -int(config.RawRetentionDays))
	processedCutoff := now.AddDate(0, 0, -int(config.ProcessedRetentionDays))
	processed, err := digest.Processed.ListProcessed(ctx)
	if err != nil {
		return err
	}
	chats, err := digest.Store.Chats()
	if err != nil {
		return err
	}
	var failures []error
	for _, chat := range chats {
		if _, err := digest.Store.Prune(chat, rawCutoff, processedCutoff, processed); err != nil {
			failures = append(failures, err)
		}
	}
	summaryCutoff := now.AddDate(0, 0, -int(config.SummaryRetentionDays))
	if _, err := PruneSummaries(digest.Root, summaryCutoff); err != nil {
		failures = append(failures, err)
	}
	return errors.Join(failures...)
}

// run is one digest over window; the caller holds the lock.
func (digest *Digest) run(ctx context.Context, window domain.DigestWindow, config settingsdomain.Config) (Outcome, error) {
	records, err := digest.Store.Window(window.Start, window.End)
	if err != nil {
		return Ran, err
	}
	slog.InfoContext(ctx, "inbox digest started", "period_id", window.PeriodID, "records", len(records))
	labels := digest.names.resolve(records, digest.Titles)
	processed, err := digest.Processed.ListProcessed(ctx)
	if err != nil {
		return Ran, err
	}
	surfaced := digest.surfaced(ctx)
	candidates, err := digest.selectCandidates(ctx, records, processed, surfaced)
	if err != nil {
		slog.WarnContext(ctx, "inbox digest analysis failed", "error", err)
		if digest.Notify != nil {
			if notifyErr := digest.Notify(ctx, fmt.Sprintf("Inbox digest 分析失敗：%v", err)); notifyErr != nil {
				slog.ErrorContext(ctx, "could not tell the home chat that the digest failed", "error", notifyErr)
			}
		}
		return AnalysisFailed, nil
	}

	contents := digest.summarizeTopics(ctx, window, records)
	digest.writeSummaries(window, records, candidates, labels, contents)

	list := buildConfirmList(window, candidates, labels)
	run := domain.DigestRun{End: window.End, At: digest.Now()}
	for _, candidate := range candidates {
		run.Candidates = append(run.Candidates, newCandidate(candidate, labels))
	}
	if err := digest.Candidates.SaveDigest(ctx, run); err != nil {
		return Ran, err
	}
	digest.classified, digest.contents = nil, nil
	slog.InfoContext(ctx, "inbox digest recorded", "period_id", window.PeriodID, "candidates", len(candidates))
	// The candidates are committed: a list that cannot be sent is not sent again, the panel lists them.
	if len(list.Entries) > 0 && digest.Confirm != nil {
		if err := digest.Confirm.Send(ctx, list); err != nil {
			slog.ErrorContext(ctx, "could not send the inbox confirmation list", "error", err)
		} else {
			digest.Reminders.Record(ctx, reminder.Digest, listSubjects(list), digest.Now())
		}
	}
	digest.tellSummaries(ctx, window, contents, labels)
	if _, err := digest.Candidates.DeleteProcessedBefore(ctx, digest.Now().AddDate(0, 0, -int(config.Inbox.SummaryRetentionDays))); err != nil {
		slog.ErrorContext(ctx, "could not delete the expired inbox candidates", "error", err)
	}
	return Ran, nil
}

// tellSummaries sends the content summaries of a recorded run to the owner; one that cannot be sent is not sent again.
func (digest *Digest) tellSummaries(ctx context.Context, window domain.DigestWindow, contents map[threadKey][]string, labels map[threadKey]resolvedLabels) {
	if digest.Tell == nil {
		return
	}
	var sections []domain.SummarySection
	for _, key := range slices.SortedFunc(maps.Keys(contents), compareKeys) {
		sections = append(sections, domain.SummarySection{ChatTitle: labels[key].chatTitle, ThreadTitle: labels[key].threadTitle, Lines: contents[key]})
	}
	for _, text := range domain.SummaryMessages(window.Start, window.End, sections, summaryTextLimit) {
		if err := digest.Tell(ctx, text); err != nil {
			slog.WarnContext(ctx, "could not send the group summaries", "period_id", window.PeriodID, "error", err)
		}
	}
}

// surfaced is the sources a suggestion owns; a source that cannot be read leaves every message eligible.
func (digest *Digest) surfaced(ctx context.Context) map[domain.SourceRef]struct{} {
	if digest.Surfaced == nil {
		return nil
	}
	surfaced, err := digest.Surfaced.SurfacedSources(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "could not read the sources a suggestion owns", "error", err)
		return nil
	}
	return surfaced
}

// selectedRecord is a message the classifier calls a task, with the title it gave.
type selectedRecord struct {
	domain.Record
	title string
}

// selectCandidates picks the incoming messages of the window that are not unaddressed group messages, were not
// processed, were not answered later in the same chat and topic, that no suggestion owns, and that the classifier calls
// a request or a task. The messages are
// asked in batches; the answers stay in digest.classified, so a run that fails part way asks the rest only.
func (digest *Digest) selectCandidates(ctx context.Context, records []domain.Record, processed domain.ProcessedSet, surfaced map[domain.SourceRef]struct{}) ([]selectedRecord, error) {
	var eligible, pending []domain.Record
	for _, record := range records {
		if record.Direction != domain.In || record.Unaddressed() || processed.Has(record) || answeredLater(records, record) {
			continue
		}
		if _, owned := surfaced[record.SourceRef()]; owned {
			continue
		}
		eligible = append(eligible, record)
		if _, known := digest.classified[record.SourceRef()]; !known {
			pending = append(pending, record)
		}
	}
	for _, batch := range classifyBatches(pending) {
		results, err := digest.Classifier.Classify(ctx, batch)
		if err != nil {
			return nil, err
		}
		if len(results) != len(batch) {
			return nil, fmt.Errorf("classifier answered %d of %d messages", len(results), len(batch))
		}
		if digest.classified == nil {
			digest.classified = map[domain.SourceRef]Classification{}
		}
		for index, record := range batch {
			digest.classified[record.SourceRef()] = results[index]
		}
	}
	var selected []selectedRecord
	for _, record := range eligible {
		if result := digest.classified[record.SourceRef()]; result.IsTask {
			selected = append(selected, selectedRecord{Record: record, title: result.Title})
		}
	}
	return selected, nil
}

// classifyBatches splits records, in order, into the batches of one classifier turn: at most MaxClassifyBatch messages
// and maxClassifyChars characters of text, a longer message alone.
func classifyBatches(records []domain.Record) [][]domain.Record {
	var batches [][]domain.Record
	var batch []domain.Record
	chars := 0
	for _, record := range records {
		length := 0
		if record.Text != nil {
			length = utf8.RuneCountInString(*record.Text)
		}
		if len(batch) == MaxClassifyBatch || len(batch) > 0 && chars+length > maxClassifyChars {
			batches, batch, chars = append(batches, batch), nil, 0
		}
		batch, chars = append(batch, record), chars+length
	}
	if len(batch) > 0 {
		batches = append(batches, batch)
	}
	return batches
}

func sameThread(left, right domain.Record) bool {
	if left.ThreadID == nil || right.ThreadID == nil {
		return left.ThreadID == right.ThreadID
	}
	return *left.ThreadID == *right.ThreadID
}

// answeredLater reports whether the operator sent a message to the chat and topic of the record after it.
func answeredLater(records []domain.Record, record domain.Record) bool {
	sent, err := time.Parse(time.RFC3339, record.Date)
	if err != nil {
		return false
	}
	for _, later := range records {
		at, err := time.Parse(time.RFC3339, later.Date)
		if err == nil && later.Direction == domain.Out && later.ChatID == record.ChatID && sameThread(later, record) && at.After(sent) {
			return true
		}
	}
	return false
}

// threadKey groups the records of one chat and topic.
type threadKey struct {
	chatID    int64
	thread    string
	hasThread bool
}

func keyOf(record domain.Record) threadKey {
	key := threadKey{chatID: record.ChatID}
	if record.ThreadID != nil {
		key.thread, key.hasThread = *record.ThreadID, true
	}
	return key
}

func (key threadKey) threadID() *string {
	if !key.hasThread {
		return nil
	}
	return &key.thread
}

func compareKeys(left, right threadKey) int {
	if byChat := cmp.Compare(left.chatID, right.chatID); byChat != 0 {
		return byChat
	}
	if left.hasThread != right.hasThread {
		if !left.hasThread {
			return -1
		}
		return 1
	}
	return cmp.Compare(left.thread, right.thread)
}

// summarizeTopics has the content summary written of every topic of the window that has a group row; a topic whose
// turn fails or answers unreadably gets none, and the digest goes on. Answers are kept until the run is recorded.
func (digest *Digest) summarizeTopics(ctx context.Context, window domain.DigestWindow, records []domain.Record) map[threadKey][]string {
	if digest.Summarizer == nil {
		return nil
	}
	topics := map[threadKey][]domain.Record{}
	grouped := map[threadKey]bool{}
	for _, record := range records {
		key := keyOf(record)
		topics[key] = append(topics[key], record)
		grouped[key] = grouped[key] || record.Group
	}
	keys := make([]threadKey, 0, len(topics))
	for key := range topics {
		if grouped[key] {
			keys = append(keys, key)
		}
	}
	slices.SortFunc(keys, compareKeys)
	contents := map[threadKey][]string{}
	for _, key := range keys {
		cached := contentKey{period: window.PeriodID, topic: key}
		if lines, done := digest.contents[cached]; done {
			contents[key] = lines
			continue
		}
		topic := topics[key]
		slices.SortStableFunc(topic, compareRecordOrder)
		raw, err := digest.Summarizer.SummarizeTopic(ctx, domain.BuildTopicSummaryPrompt(topic))
		var lines []string
		readable := false
		if err == nil {
			lines, readable = domain.ParseTopicSummary(raw)
			if !readable {
				err = fmt.Errorf("content summary answer is unreadable: %q", truncateRunes(untrusted.Sanitize(raw), answerLimit))
			}
		}
		if err != nil {
			slog.WarnContext(ctx, "could not summarize an inbox topic", "chat_id", key.chatID, "period_id", window.PeriodID, "error", err)
			continue
		}
		if digest.contents == nil {
			digest.contents = map[contentKey][]string{}
		}
		digest.contents[cached] = lines
		contents[key] = lines
	}
	return contents
}

func (digest *Digest) writeSummaries(window domain.DigestWindow, records []domain.Record, candidates []selectedRecord, labels map[threadKey]resolvedLabels, contents map[threadKey][]string) {
	counts := map[threadKey]int{}
	for _, record := range records {
		counts[keyOf(record)]++
	}
	keys := make([]threadKey, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, compareKeys)
	generated := taipei.In(digest.Now()).Format(time.RFC3339)
	for _, key := range keys {
		resolved := labels[key]
		var pending []string
		for _, candidate := range candidates {
			if keyOf(candidate.Record) == key {
				pending = append(pending, domain.CandidateLabel(candidate.Record, resolved.chatTitle))
			}
		}
		overview := fmt.Sprintf("此時段共 %d 則訊息，無待確認請求。", counts[key])
		if len(pending) > 0 {
			overview = fmt.Sprintf("此時段共 %d 則訊息，其中 %d 則待確認：%s", counts[key], len(pending), pending[0])
		}
		threadTitle := "—"
		if resolved.threadTitle != nil {
			threadTitle = *resolved.threadTitle
		}
		input := SummaryInput{
			ChatID: key.chatID, ChatTitle: resolved.chatTitle, ThreadID: key.threadID(), ThreadTitle: threadTitle,
			PeriodStart: taipei.In(window.Start).Format(time.RFC3339), PeriodEnd: taipei.In(window.End).Format(time.RFC3339),
			Timezone: taipei.Name, GeneratedAt: generated, PeriodID: window.PeriodID, Overview: overview, PendingLines: pending, OtherLines: contents[key],
		}
		if err := WriteSummary(digest.Root, input); err != nil {
			slog.Warn("could not write an inbox summary", "chat_id", key.chatID, "error", err)
		}
	}
}

func buildConfirmList(window domain.DigestWindow, candidates []selectedRecord, labels map[threadKey]resolvedLabels) domain.ConfirmList {
	start, end := taipei.In(window.Start), taipei.In(window.End)
	list := domain.ConfirmList{Header: domain.ConfirmHeader(end.Format("2006-01-02"), start.Format("1504"), end.Format("1504"), taipei.Name)}
	for index, candidate := range candidates {
		resolved := labels[keyOf(candidate.Record)]
		label := domain.CandidateLabel(candidate.Record, resolved.chatTitle)
		if title := newCandidate(candidate, labels).Normalized().Title; title != nil {
			label = domain.TitledCandidateLabel(candidate.Record, resolved.chatTitle, *title)
		}
		list.Entries = append(list.Entries, domain.ConfirmEntry{
			ChatID: candidate.ChatID, ThreadID: candidate.ThreadID, MessageID: candidate.MessageID,
			Text: domain.ConfirmEntryText(index+1, label, domain.ThreadLabel(candidate.ThreadID, resolved.threadTitle)),
		})
	}
	return list
}

func newCandidate(selected selectedRecord, labels map[threadKey]resolvedLabels) domain.NewCandidate {
	record := selected.Record
	resolved := labels[keyOf(record)]
	chatTitle := resolved.chatTitle
	found := domain.NewCandidate{
		ChatID: record.ChatID, MessageID: record.MessageID, Label: domain.CandidateLabel(record, chatTitle),
		ChatTitle: &chatTitle, ThreadTitle: resolved.threadTitle, Title: &selected.title,
	}
	if record.ThreadID != nil {
		found.ThreadKey = *record.ThreadID
	}
	if record.Text != nil {
		found.Text = *record.Text
	}
	if at, err := time.Parse(time.RFC3339, record.Date); err == nil {
		found.MessageDate = &at
	}
	return found
}

// listSubjects is the reminder subjects of the entries of a confirmation list.
func listSubjects(list domain.ConfirmList) []string {
	subjects := make([]string, 0, len(list.Entries))
	for _, entry := range list.Entries {
		subjects = append(subjects, reminder.MessageSubject(entry.ChatID, ThreadKeyOf(entry.ThreadID), entry.MessageID))
	}
	return subjects
}
