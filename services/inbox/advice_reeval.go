package inbox

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"telebrain/domain/entityref"
	"telebrain/domain/hometopic"
	domain "telebrain/domain/inbox"
	"telebrain/domain/untrusted"
	"telebrain/services/telegram"
)

// dueReeval is a re-evaluation that is due: of one delivered advice, or of the group a topic holds.
type dueReeval struct {
	members  []domain.AdviceBatch
	triggers []domain.Record
	// highest is the largest message id of the single advice's triggers.
	highest int64
	group   bool
}

// reevaluate re-evaluates the delivered advice that new messages of their topic may change, then the tracked advice
// whose counterpart wrote elsewhere, at most 3 in all per tick. Unaddressed group messages that no addressed message
// takes in (domain.WithLeadIns) take no part in the re-evaluation of a topic; the counterpart check sees every message.
func (runner *AdviceRunner) reevaluate(ctx context.Context, whitelist []int64, now time.Time) error {
	window, err := runner.Store.Window(now.Add(-adviceWindow), now)
	if err != nil {
		return err
	}
	records := slices.DeleteFunc(domain.WithLeadIns(window), domain.Record.Unaddressed)
	open, err := runner.Repo.ListOpenSent(ctx)
	if err != nil {
		return err
	}
	var due []dueReeval
	seen := map[string]bool{}
	for _, batch := range open {
		if !slices.Contains(whitelist, batch.SourceChatID) {
			continue
		}
		group, err := runner.Repo.ListTopicGroup(ctx, batch.SourceChatID, batch.SourceThreadKey, now)
		if err != nil {
			return err
		}
		var job dueReeval
		var isDue bool
		if slices.ContainsFunc(group, func(member domain.AdviceBatch) bool { return member.ID == batch.ID }) {
			topic := fmt.Sprintf("%d/%s", batch.SourceChatID, batch.SourceThreadKey)
			if seen[topic] {
				continue
			}
			seen[topic] = true
			job, isDue, err = runner.dueGroup(ctx, group, records, now)
		} else {
			job, isDue, err = runner.dueSingle(ctx, batch, records, now)
		}
		if err != nil {
			return err
		}
		if isDue {
			due = append(due, job)
		}
	}
	ran := due[:min(len(due), domain.MaxReevalPerTick)]
	for _, job := range ran {
		var err error
		if job.group {
			err = runner.runGroup(ctx, job.members, job.triggers, now)
		} else {
			err = runner.runSingle(ctx, job.members[0], records, job.highest, now)
		}
		if err != nil {
			return err
		}
	}
	return runner.checkCounterparts(ctx, open, whitelist, window, domain.MaxReevalPerTick-len(ran), now)
}

func highestOf(records []domain.Record) int64 {
	var highest int64
	for _, record := range records {
		highest = max(highest, record.MessageID)
	}
	return highest
}

func inboundOf(records []domain.Record) []*domain.Record {
	var inbound []*domain.Record
	for index := range records {
		if records[index].Direction == domain.In {
			inbound = append(inbound, &records[index])
		}
	}
	return inbound
}

func (runner *AdviceRunner) dueGroup(ctx context.Context, group []domain.AdviceBatch, records []domain.Record, now time.Time) (dueReeval, bool, error) {
	assigned, err := runner.Repo.AssignedMessageIDs(ctx, group[0].SourceChatID, group[0].SourceThreadKey)
	if err != nil {
		return dueReeval{}, false, err
	}
	var triggers []domain.Record
	for _, record := range domain.CollectGroupTriggers(group, records, assigned) {
		triggers = append(triggers, *record)
	}
	if len(triggers) == 0 {
		return dueReeval{}, false, nil
	}
	highest := highestOf(triggers)
	leader := group[0]
	for _, member := range group {
		if member.ReevalAttempts >= leader.ReevalAttempts {
			leader = member
		}
	}
	if leader.ReevalAttempts >= domain.MaxAttempts {
		if leader.ReevalReservationExpired(now) {
			ids := make([]int64, 0, len(group))
			for _, member := range group {
				ids = append(ids, member.ID)
			}
			if err := runner.Repo.AdvanceExhaustedGroupReeval(ctx, ids, highest, now); err != nil {
				return dueReeval{}, false, err
			}
			slog.ErrorContext(ctx, "inbox advice group re-evaluation attempt budget exhausted before completion", "members", ids, "message", highest)
			if err := runner.releaseInbound(ctx, group[0], triggers, now); err != nil {
				return dueReeval{}, false, err
			}
		}
		return dueReeval{}, false, nil
	}
	if !leader.ReevalAttemptDue(now) {
		return dueReeval{}, false, nil
	}
	return dueReeval{members: group, triggers: triggers, group: true}, true, nil
}

func (runner *AdviceRunner) dueSingle(ctx context.Context, batch domain.AdviceBatch, records []domain.Record, now time.Time) (dueReeval, bool, error) {
	triggering := batch.TriggeringRecords(records, false)
	if len(triggering) == 0 || !slices.ContainsFunc(triggering, func(record *domain.Record) bool { return record.Direction == domain.Out }) {
		return dueReeval{}, false, nil
	}
	highest := int64(0)
	for _, record := range triggering {
		highest = max(highest, record.MessageID)
	}
	if batch.ReevalAttempts >= domain.MaxAttempts {
		if batch.ReevalReservationExpired(now) {
			slog.ErrorContext(ctx, "inbox advice re-evaluation attempt budget exhausted before completion", "batch", batch.ID, "message", highest)
			return dueReeval{}, false, runner.Repo.AdvanceExhaustedReeval(ctx, batch.ID, highest, now)
		}
		return dueReeval{}, false, nil
	}
	if !batch.ReevalAttemptDue(now) {
		return dueReeval{}, false, nil
	}
	return dueReeval{members: []domain.AdviceBatch{batch}, highest: highest}, true, nil
}

// releaseInbound gives the inbound triggers of a group whose re-evaluation failed for good to a new batch, so they are
// analyzed like any other unassigned message.
func (runner *AdviceRunner) releaseInbound(ctx context.Context, sample domain.AdviceBatch, triggers []domain.Record, now time.Time) error {
	inbound := inboundOf(triggers)
	if len(inbound) == 0 {
		return nil
	}
	snapshot, sources, maxID := domain.SnapshotFromAnchorRecords(inbound)
	_, _, err := runner.Repo.CreateBatch(ctx, domain.NewAdviceBatch{
		SourceChatID: sample.SourceChatID, SourceThreadKey: sample.SourceThreadKey, InputSnapshot: snapshot,
		HomeChatID: sample.HomeChatID, HomeThreadID: sample.HomeThreadID, Sources: sources, SnapshotMaxMessageID: maxID,
	}, now)
	return err
}

// groupOutputLogChars is the rune limit of the model output in the failure log of a group re-evaluation.
const groupOutputLogChars = 2000

// failGroup records a failed group re-evaluation. raw is the model output the failure came from, or "" when the
// analyzer produced none; it is logged sanitized and cut to groupOutputLogChars.
func (runner *AdviceRunner) failGroup(ctx context.Context, members []domain.AdviceBatch, triggers []domain.Record, raw string, cause error, now time.Time) error {
	ids := memberIDs(members)
	exhausted, err := runner.Repo.RecordGroupReevalFailure(ctx, ids, cause.Error(), highestOf(triggers), runner.Now())
	if err != nil {
		return err
	}
	triggerIDs := make([]int64, 0, len(triggers))
	for _, record := range triggers {
		triggerIDs = append(triggerIDs, record.MessageID)
	}
	attributes := []any{"members", ids, "trigger_ids", triggerIDs, "inbound_ids", inboundIDsOf(triggers), "exhausted", exhausted, "error", cause}
	if raw != "" {
		attributes = append(attributes, "output", truncateRunes(untrusted.Sanitize(raw), groupOutputLogChars))
	}
	slog.ErrorContext(ctx, "inbox advice group re-evaluation failed", attributes...)
	if exhausted {
		return runner.releaseInbound(ctx, members[0], triggers, now)
	}
	return nil
}

// inboundIDsOf are the message ids of the inbound records, in order.
func inboundIDsOf(records []domain.Record) []int64 {
	ids := []int64{}
	for _, record := range records {
		if record.Direction == domain.In {
			ids = append(ids, record.MessageID)
		}
	}
	return ids
}

func memberIDs(members []domain.AdviceBatch) []int64 {
	ids := make([]int64, 0, len(members))
	for _, member := range members {
		ids = append(ids, member.ID)
	}
	return ids
}

// runGroup has the group of a topic re-evaluated and writes the outcome in one transaction; it then edits the notices
// of the members it changed and pings the operator when the counterpart's message changed one.
func (runner *AdviceRunner) runGroup(ctx context.Context, members []domain.AdviceBatch, triggers []domain.Record, now time.Time) error {
	ids := memberIDs(members)
	reserved, err := runner.Repo.ReserveGroupReeval(ctx, ids, now, domain.RetryDelay)
	if err != nil || !reserved {
		return err
	}
	triggerRefs := make([]*domain.Record, 0, len(triggers))
	for index := range triggers {
		triggerRefs = append(triggerRefs, &triggers[index])
	}
	input := domain.BuildGroupReevalInput(members, triggerRefs)
	levels := make(map[int64]domain.ReevalLevel, len(members))
	for _, member := range members {
		if levels[member.ID], err = runner.reevalLevel(ctx, member, triggers); err != nil {
			return err
		}
	}
	inboundIDs := inboundIDsOf(triggers)
	photos, keepPhotos, dropStaged, unavailable := runner.groupPhotos(ctx, members, triggers, now)
	defer dropStaged()
	// as in the analysis: only the last attempt goes on without the photos
	attempts := 0
	for _, member := range members {
		attempts = max(attempts, member.ReevalAttempts+1)
	}
	if unavailable != nil && attempts < domain.MaxAttempts {
		slog.InfoContext(ctx, "inbox advice group re-evaluation waits for the photos", "members", ids, "error", unavailable)
		return nil
	}
	raw, err := runner.Analyzer.ReevaluateGroup(ctx, input, levels, taiwanDay(now), photos, runner.OwnerHabits.For(ctx, members[0].SourceChatID)...)
	var parsed domain.GroupReevalOutcome
	if err == nil {
		parsed, err = domain.ParseGroupReevalOutput(raw, ids, inboundIDs, levels)
	}
	if err != nil {
		return runner.failGroup(ctx, members, triggers, raw, err, now)
	}

	commit := domain.GroupCommit{MemberIDs: ids, States: map[int64]domain.AdviceState{}, Watermark: highestOf(triggers), Assignments: parsed.Assignments, ResolvedAt: now}
	for _, member := range members {
		commit.States[member.ID] = domain.StateOf(member.ResultJSON)
	}
	changed := map[int64]domain.AdviceAnalysisResult{}
	pinged := map[int64]bool{}
	var todos []domain.GroupMemberOutcome
	for _, outcome := range parsed.Suggestions {
		if !slices.ContainsFunc(members, func(member domain.AdviceBatch) bool { return member.ID == outcome.AdviceID }) {
			continue
		}
		switch outcome.Decision {
		case domain.GroupResolved:
			commit.Resolutions = append(commit.Resolutions, outcome.AdviceID)
		case domain.GroupTodo:
			todos = append(todos, outcome)
		case domain.GroupUpdate, domain.GroupTrack:
			warnTrimmed(ctx, outcome.AdviceID, *outcome.Update)
			member := members[slices.IndexFunc(members, func(member domain.AdviceBatch) bool { return member.ID == outcome.AdviceID })]
			change, err := runner.contentChange(ctx, member, outcome.Update, triggers, now)
			if err != nil {
				return runner.failGroup(ctx, members, triggers, raw, err, now)
			}
			commit.Updates = append(commit.Updates, domain.GroupMemberUpdate{AdviceID: outcome.AdviceID, ContentChange: change})
			// the write keeps the stored title; the notice must show it too
			changed[outcome.AdviceID] = outcome.Update.WithStoredTitle(member.ResultJSON)
			pinged[outcome.AdviceID] = runner.assignedInbound(parsed.Assignments, triggers, outcome.AdviceID)
		}
	}
	if batch, found := unassignedBatch(parsed.Assignments, triggers, members[0]); found {
		commit.NewBatch = &batch
	}
	dropped, committed, err := runner.Repo.CommitGroupReeval(ctx, commit, runner.Now())
	if err != nil || !committed {
		return err
	}
	if len(dropped) > 0 {
		slog.InfoContext(ctx, "inbox advice group results dropped for advice that changed meanwhile", "members", dropped)
	}
	keepPhotos(slices.DeleteFunc(slices.Clone(parsed.Assignments), func(assignment domain.GroupAssignment) bool {
		return assignment.AdviceID != nil && slices.Contains(dropped, *assignment.AdviceID)
	}))
	for _, member := range members {
		if slices.Contains(dropped, member.ID) {
			continue
		}
		if result, isChanged := changed[member.ID]; isChanged {
			runner.showUpdate(ctx, member, result)
			if pinged[member.ID] {
				runner.sendProgressPing(ctx, member, result.Summary, now)
			}
		}
		if slices.Contains(commit.Resolutions, member.ID) {
			runner.noticeResolved(ctx, member, now)
		}
	}
	for _, outcome := range todos {
		if slices.Contains(dropped, outcome.AdviceID) {
			continue
		}
		runner.addTodo(ctx, outcome.AdviceID, *outcome.Todo, now)
	}
	return nil
}

// assignedInbound reports whether an inbound trigger was assigned to the advice.
func (runner *AdviceRunner) assignedInbound(assignments []domain.GroupAssignment, triggers []domain.Record, adviceID int64) bool {
	for _, assignment := range assignments {
		if assignment.AdviceID == nil || *assignment.AdviceID != adviceID {
			continue
		}
		if slices.ContainsFunc(triggers, func(record domain.Record) bool {
			return record.MessageID == assignment.MessageID && record.Direction == domain.In
		}) {
			return true
		}
	}
	return false
}

// unassignedBatch is the new batch for the triggers the group assigned to no advice.
func unassignedBatch(assignments []domain.GroupAssignment, triggers []domain.Record, sample domain.AdviceBatch) (domain.NewAdviceBatch, bool) {
	var anchors []*domain.Record
	for _, assignment := range assignments {
		if assignment.AdviceID != nil {
			continue
		}
		for index := range triggers {
			if triggers[index].MessageID == assignment.MessageID {
				anchors = append(anchors, &triggers[index])
			}
		}
	}
	if len(anchors) == 0 {
		return domain.NewAdviceBatch{}, false
	}
	snapshot, sources, maxID := domain.SnapshotFromAnchorRecords(anchors)
	return domain.NewAdviceBatch{
		SourceChatID: sample.SourceChatID, SourceThreadKey: sample.SourceThreadKey, InputSnapshot: snapshot,
		HomeChatID: sample.HomeChatID, HomeThreadID: sample.HomeThreadID, Sources: sources, SnapshotMaxMessageID: maxID,
		ChatTitle: sample.SourceChatTitle, ThreadTitle: sample.SourceThreadTitle,
	}, true
}

// runSingle has one delivered advice re-evaluated and writes the outcome.
func (runner *AdviceRunner) runSingle(ctx context.Context, batch domain.AdviceBatch, records []domain.Record, highest int64, now time.Time) error {
	reserved, err := runner.Repo.ReserveReeval(ctx, batch.ID, now, domain.RetryDelay)
	if err != nil || !reserved {
		return err
	}
	input := batch.BuildReevalInput(records, false)
	inbound := batch.TriggeringInboundRefs(records, false)
	var triggers []domain.Record
	for _, record := range batch.TriggeringRecords(records, false) {
		triggers = append(triggers, *record)
	}
	level, err := runner.reevalLevel(ctx, batch, triggers)
	if err != nil {
		return err
	}
	fail := func(cause error) error {
		_, err := runner.Repo.RecordReevalFailure(ctx, batch.ID, cause.Error(), highest, runner.Now())
		slog.ErrorContext(ctx, "inbox advice re-evaluation failed", "batch", batch.ID, "error", cause)
		return err
	}
	raw, err := runner.Analyzer.Reevaluate(ctx, input, level, taiwanDay(now), runner.storedPhotos(ctx, batch, records), runner.OwnerHabits.For(ctx, batch.SourceChatID)...)
	var outcome domain.ReevalOutcome
	if err == nil {
		outcome, err = domain.ParseReevalOutput(raw, level)
	}
	if err != nil {
		return fail(err)
	}
	state := domain.StateOf(batch.ResultJSON)
	// stale gives back the attempt of a result that was not written because the advice changed meanwhile
	stale := func(err error) error {
		if err != nil {
			return err
		}
		return runner.Repo.ReleaseStaleReeval(ctx, batch.ID, state, runner.Now())
	}
	switch outcome.Decision {
	case domain.ReevalResolved:
		committed, err := runner.Repo.CommitReevalResolved(ctx, batch.ID, state, now, highest, inbound)
		if err != nil || !committed {
			return stale(err)
		}
		runner.noticeResolved(ctx, batch, now)
	case domain.ReevalUpdate, domain.ReevalTrackDecision:
		warnTrimmed(ctx, batch.ID, *outcome.Update)
		change, err := runner.contentChange(ctx, batch, outcome.Update, triggers, now)
		if err != nil {
			return fail(err)
		}
		committed, err := runner.Repo.CommitReevalChange(ctx, batch.ID, state, change, highest, inbound, runner.Now())
		if err != nil || !committed {
			return stale(err)
		}
		runner.showUpdate(ctx, batch, outcome.Update.WithStoredTitle(batch.ResultJSON))
	case domain.ReevalSeparate:
		committed, err := runner.Repo.CommitReevalSeparate(ctx, batch.ID, state, highest, runner.Now())
		if err != nil || !committed {
			return stale(err)
		}
	case domain.ReevalUnchanged, domain.ReevalTodoDecision:
		committed, err := runner.Repo.CommitReevalUnchanged(ctx, batch.ID, state, highest, inbound, runner.Now())
		if err != nil || !committed {
			return stale(err)
		}
		if outcome.Todo != nil {
			runner.addTodo(ctx, batch.ID, *outcome.Todo, now)
		}
	}
	return nil
}

// RewriteNotice implements command.AdviceNotices: the delivered notice shows the new content, with no new message. It
// does not wait for a running tick.
func (runner *AdviceRunner) RewriteNotice(ctx context.Context, batch domain.AdviceBatch, suggestion domain.AdviceAnalysisResult) {
	runner.attached.Lock()
	chat := runner.noticeChat
	runner.attached.Unlock()
	if chat == nil || batch.SentMessageID == nil {
		return
	}
	text := domain.FormatInboxAdviceNotification(batch, suggestion, noticeLimit)
	if err := chat.EditMessageHTML(ctx, batch.HomeChatID, *batch.SentMessageID, text, adviceKeyboardFor(batch, suggestion)); err != nil {
		slog.ErrorContext(ctx, "inbox advice home notification edit failed", "batch", batch.ID, "error", err)
	}
}

// RestoreKeyboard implements command.AdviceKeyboards: the delivered notice gets the keyboard of the advice as it now
// is, with its text unchanged. It does not wait for a running tick.
func (runner *AdviceRunner) RestoreKeyboard(ctx context.Context, batch domain.AdviceBatch) {
	runner.attached.Lock()
	chat := runner.noticeChat
	runner.attached.Unlock()
	if chat == nil || batch.SentMessageID == nil {
		return
	}
	if err := chat.EditReplyMarkup(ctx, batch.HomeChatID, *batch.SentMessageID, adviceKeyboard(batch)); err != nil {
		slog.ErrorContext(ctx, "inbox advice home notification keyboard edit failed", "batch", batch.ID, "error", err)
	}
}

// showUpdate rewrites the notice of a delivered advice with the text and the buttons of suggestion.
func (runner *AdviceRunner) showUpdate(ctx context.Context, batch domain.AdviceBatch, suggestion domain.AdviceAnalysisResult) {
	runner.editNotice(ctx, batch, domain.FormatInboxAdviceNotification(batch, suggestion, noticeLimit), adviceKeyboardFor(batch, suggestion))
}

// editNotice rewrites the notice of a delivered advice; a failure is logged and does not stop the tick.
func (runner *AdviceRunner) editNotice(ctx context.Context, batch domain.AdviceBatch, text string, keyboard telegram.InlineKeyboardMarkup) {
	if runner.chat == nil {
		return
	}
	if batch.SentMessageID == nil {
		slog.ErrorContext(ctx, "inbox advice re-evaluation has no sent message id", "batch", batch.ID)
		return
	}
	if err := runner.chat.EditMessageHTML(ctx, batch.HomeChatID, *batch.SentMessageID, text, keyboard); err != nil {
		slog.ErrorContext(ctx, "inbox advice home notification edit failed", "batch", batch.ID, "error", err)
	}
}

// sendProgressPing replies to the notice of an advice the counterpart's message changed.
func (runner *AdviceRunner) sendProgressPing(ctx context.Context, batch domain.AdviceBatch, summary string, now time.Time) {
	runner.replyToNotice(ctx, batch, fmt.Sprintf(progressTextPattern, entityref.Format(entityref.Advice, batch.ID), truncateRunes(summary, domain.ProgressSummaryLimit)), now)
}

// replyToNotice replies to the notice of an advice and keeps the reply in the discussion of the advice.
func (runner *AdviceRunner) replyToNotice(ctx context.Context, batch domain.AdviceBatch, text string, now time.Time) {
	if runner.chat == nil {
		return
	}
	if batch.SentMessageID == nil {
		slog.ErrorContext(ctx, "inbox advice reply has no sent message id", "batch", batch.ID)
		return
	}
	sentID, err := runner.chat.SendReply(hometopic.To(ctx, hometopic.Inbox), batch.HomeChatID, batch.HomeThreadID, *batch.SentMessageID, text)
	if err != nil {
		slog.ErrorContext(ctx, "inbox advice reply failed", "batch", batch.ID, "error", err)
		return
	}
	_, err = runner.Repo.RecordDiscussionMessage(ctx, domain.AdviceDiscussionMessage{
		AdviceID: batch.ID, Role: "brain", Text: text, Via: "telegram", ChatID: batch.HomeChatID, ThreadID: batch.HomeThreadID, TelegramMessageID: &sentID,
	}, runner.Now())
	if err != nil {
		slog.ErrorContext(ctx, "inbox advice reply discussion record failed", "batch", batch.ID, "error", err)
	}
}
func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}

// contentChange is the write of a re-evaluation update of member at now; it applies domain.KeepKindAndMemo to update.
// When the update carries a kind or a tracking, both are written. The next reminder is written only for a tracking that
// starts, which also gets since and the counterparts, for one that ends, which loses its reminder, and for a changed due
// date whose reminder is still ahead.
func (runner *AdviceRunner) contentChange(ctx context.Context, member domain.AdviceBatch, update *domain.AdviceAnalysisResult, triggers []domain.Record, now time.Time) (domain.ContentChange, error) {
	carried := update.Kind != "" || update.Tracking != nil
	before := domain.StoredKind(member.ResultJSON)
	update.KeepKindAndMemo(member.ResultJSON)
	change := domain.ContentChange{KindAndTracking: carried, KeepRemind: true}
	switch {
	case !carried:
	case before != domain.KindTrack && update.Kind == domain.KindTrack && update.Tracking != nil:
		started := update.Tracking.Started(now, runner.counterparts(ctx, member, triggers))
		update.Tracking = &started
		remind := started.FirstRemind(now)
		change.TrackNextRemindAt, change.KeepRemind, change.StartsTracking = &remind, false, true
	case before == domain.KindTrack && update.Kind != domain.KindTrack:
		change.KeepRemind = false
	case before == domain.KindTrack && update.Tracking != nil:
		if stored := domain.StoredTracking(member.ResultJSON); stored == nil || stored.DueDate != update.Tracking.DueDate {
			if remind, later := update.Tracking.RemindAfterDueChange(now); later {
				change.TrackNextRemindAt, change.KeepRemind = &remind, false
			}
		}
	}
	encoded, err := update.JSON()
	if err != nil {
		return domain.ContentChange{}, err
	}
	change.ResultJSON = string(encoded)
	return change, nil
}

// counterparts are the Telegram user ids a tracking of the advice waits on: the senders of the inbound triggers, newest
// first, then of the inbound messages the advice owns, newest first, then the source chat when it is a private chat.
func (runner *AdviceRunner) counterparts(ctx context.Context, batch domain.AdviceBatch, triggers []domain.Record) []int64 {
	var ids []int64
	for index := len(triggers) - 1; index >= 0; index-- {
		if triggers[index].Direction == domain.In && triggers[index].FromID > 0 {
			ids = append(ids, triggers[index].FromID)
		}
	}
	owned, err := runner.Repo.OwnedInbound(ctx, batch.ID)
	if err != nil {
		slog.WarnContext(ctx, "inbox advice tracking could not read its sources", "batch", batch.ID, "error", err)
	}
	for index := len(owned) - 1; index >= 0; index-- {
		source := owned[index]
		var thread *string
		if source.ThreadKey != "" {
			thread = &source.ThreadKey
		}
		record, found, err := runner.Store.Find(source.ChatID, thread, source.MessageID)
		if err == nil && found && record.FromID > 0 {
			ids = append(ids, record.FromID)
		}
	}
	if batch.SourceChatID > 0 {
		ids = append(ids, batch.SourceChatID)
	}
	return ids
}
