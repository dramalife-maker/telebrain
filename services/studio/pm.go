package studio

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"telebrain/domain/agent"
	"telebrain/domain/studio"
	"telebrain/domain/untrusted"
	"telebrain/services/mcp"
)

// item is one prompt waiting for the PM of a studio. doneTask marks the end of a task's worker and reminderTask the
// reminder for a task's report; renew marks the notes prompt before the PM is replaced.
type item struct {
	// id is the stored row of the item, 0 for one that is not stored, such as a renewal.
	id           int64
	text         string
	doneTask     int64
	reminderTask int64
	renew        bool
	// owner marks a message of the owner, which tries a PM that could not open again at once.
	owner bool
	// passive marks a prompt that starts no PM turn: it waits for the next item that does and goes in that turn, before
	// its text. A passive item is kept in memory only; it has no stored row.
	passive bool
	// source is the message of the conversation the item carries, 0 for none; handover marks a coordinator handover.
	source   int64
	handover bool
}

// turnTrack is what the PM did in the turn of an item: the tasks it opened or sent a message to and what it said.
type turnTrack struct {
	source   int64
	handover bool
	opened   []studio.TaskRef
	sent     []studio.TaskRef
	said     []string
}

// awaitState is how far a task whose worker ended is from its report.
type awaitState int

const (
	awaitDelivered awaitState = iota + 1
	awaitQueued
	awaitReminded
)

// studioRun is what the manager keeps of a studio: its running PM, the prompts that wait for it, and the tasks whose
// report it owes.
type studioRun struct {
	id        int64
	pm        *live
	queue     []item
	pumping   bool
	awaiting  map[int64]awaitState
	lastInput int64
	// paused keeps the queue waiting and the PM asleep until the owner resumes the studio.
	paused bool
	// openFailedAt is when a PM last could not open while items waited, zero once the owner writes or a PM opens;
	// openFailing is set from a PM that could not open until one opens, so the owner is told once.
	openFailedAt time.Time
	openFailing  bool
	// current is what the PM does in the turn that runs, nil between turns and in a renewal.
	current *turnTrack
}

// runOf is the run of a studio; the caller holds the mutex.
func (manager *Manager) runOf(studioID int64) *studioRun {
	run := manager.studios[studioID]
	if run == nil {
		run = &studioRun{id: studioID, awaiting: map[int64]awaitState{}}
		manager.studios[studioID] = run
	}
	return run
}

// OwnerMessage stores a message of the owner in the PM conversation and sends it to the PM, opening one when the studio
// has none. The errors are studio.ErrMessage, studio.ErrNotFound, ErrNotRunning and an error that wraps
// agent.ErrProviderUnusable, which store nothing.
func (manager *Manager) OwnerMessage(ctx context.Context, studioID int64, body string) (studio.Message, error) {
	if _, err := manager.baseContext(); err != nil {
		return studio.Message{}, err
	}
	text, err := studio.CleanMessage(body)
	if err != nil {
		return studio.Message{}, err
	}
	config, err := manager.deps.Repo.Studio(ctx, studioID)
	if err != nil {
		return studio.Message{}, err
	}
	if config.ProviderID == nil {
		_, err = manager.resolve(ctx, config)
		return studio.Message{}, err
	}
	if err := manager.deps.Providers.CheckProvider(ctx, *config.ProviderID); err != nil {
		return studio.Message{}, err
	}
	stored, err := manager.deps.Repo.AppendMessage(ctx, studio.Message{StudioID: studioID, Role: studio.MessageOwner, Body: text, CreatedAt: manager.now()})
	if err != nil {
		return studio.Message{}, err
	}
	manager.enqueue(studioID, item{text: studio.OwnerMessagePrompt(stored), owner: true, source: stored.ID})
	return stored, nil
}

// persist stores an item for the PM of a studio, so a restart keeps it; a renewal and a passive item are not stored.
func (manager *Manager) persist(studioID int64, next *item) {
	if next.renew || next.passive || next.id != 0 {
		return
	}
	stored, err := manager.deps.Repo.QueuePM(manager.store(), studio.PMItem{
		StudioID: studioID, Body: next.text, DoneTask: next.doneTask, ReminderTask: next.reminderTask, SourceMessageID: next.source, Handover: next.handover, CreatedAt: manager.now(),
	})
	if err != nil {
		slog.WarnContext(manager.work(), "could not keep a prompt for a studio PM", "studio", studioID, "error", err)
		return
	}
	next.id = stored.ID
}

// handled forgets the stored row of an item the PM has handled.
func (manager *Manager) handled(next item) {
	if next.id == 0 {
		return
	}
	if err := manager.deps.Repo.DropPM(manager.store(), next.id); err != nil {
		slog.WarnContext(manager.work(), "could not forget a handled studio PM prompt", "item", next.id, "error", err)
	}
}

// takeNext takes from queue the first item that starts a PM turn, with the text of the passive items before it put
// first, oldest first; ok is false when only passive items wait, and queue is then returned as it is. The text of the
// item taken holds the passive text, so an item put back keeps it.
func takeNext(queue []item) (next item, rest []item, ok bool) {
	index := slices.IndexFunc(queue, func(waiting item) bool { return !waiting.passive })
	if index < 0 {
		return item{}, queue, false
	}
	next = queue[index]
	if index > 0 {
		texts := make([]string, 0, index+1)
		for _, waiting := range queue[:index] {
			texts = append(texts, waiting.text)
		}
		next.text = strings.Join(append(texts, next.text), "\n\n")
	}
	return next, slices.Clone(queue[index+1:]), true
}

// enqueue stores a prompt for the PM of a studio, queues it and runs the queue when it is not running. A message of the
// owner tries a PM that could not open again at once.
func (manager *Manager) enqueue(studioID int64, next item) {
	manager.persist(studioID, &next)
	manager.mutex.Lock()
	run := manager.runOf(studioID)
	run.queue = append(run.queue, next)
	if next.owner {
		run.openFailedAt = time.Time{}
	}
	manager.pumpLocked(run)
	manager.mutex.Unlock()
}

// pmRetryAfter is how long a studio whose PM could not open waits before the next try, unless the owner writes.
const pmRetryAfter = 5 * time.Minute

// pumpLocked runs the queue of a studio when it is not running, is not paused and its PM may be tried; the caller holds
// the mutex.
func (manager *Manager) pumpLocked(run *studioRun) {
	if run.pumping || run.paused || !manager.accepting {
		return
	}
	if !run.openFailedAt.IsZero() && manager.now().Sub(run.openFailedAt) < pmRetryAfter {
		return
	}
	run.pumping = true
	manager.group.Add(1)
	go manager.pumpPM(run)
}

// renewDue tells whether the PM of a run is due for renewal; the caller holds the mutex.
func (manager *Manager) renewDue(run *studioRun) bool {
	return run.pm != nil && !run.pm.ended && !run.paused && !run.pm.starting &&
		(manager.now().Sub(run.pm.row.StartedAt) >= studio.RenewAfter || run.lastInput > studio.RenewInputTokens)
}

// pumpPM gives the PM of a studio its prompts one turn at a time, opening a PM when there is none, and renews an idle
// PM that is due. Passive items alone neither open a PM nor give it a turn.
func (manager *Manager) pumpPM(run *studioRun) {
	defer manager.group.Done()
	for {
		manager.mutex.Lock()
		var next item
		taken, rest, hasTurn := takeNext(run.queue)
		switch {
		case !manager.accepting, run.paused:
			run.pumping = false
			manager.mutex.Unlock()
			return
		case hasTurn:
			next, run.queue = taken, rest
		case manager.renewDue(run):
			next = item{renew: true}
		default:
			run.pumping = false
			manager.mutex.Unlock()
			return
		}
		pm := run.pm
		manager.mutex.Unlock()
		if pm == nil {
			if next.renew {
				continue
			}
			opened, err := manager.openPM(run)
			if errors.Is(err, errStoppedWhileOpening) {
				manager.requeue(run, next)
				continue
			}
			if err != nil {
				slog.WarnContext(manager.work(), "could not open a studio PM", "studio", run.id, "error", err)
				manager.mutex.Lock()
				first := !run.openFailing
				run.queue = append([]item{next}, run.queue...)
				run.openFailedAt, run.openFailing = manager.now(), true
				run.pumping = false
				manager.mutex.Unlock()
				if first {
					manager.system(run.id, "PM 開不起來："+err.Error()+"。訊息先排著，稍後會再試，你再傳訊息也會馬上再試。")
				}
				return
			}
			manager.mutex.Lock()
			run.openFailedAt, run.openFailing = time.Time{}, false
			manager.mutex.Unlock()
			pm = opened
		}
		manager.pmTurn(run, pm, next)
	}
}

// requeue puts an item back at the front of the queue of a studio.
func (manager *Manager) requeue(run *studioRun, next item) {
	manager.mutex.Lock()
	run.queue = append([]item{next}, run.queue...)
	manager.mutex.Unlock()
}

// pmTurn runs one turn of the PM with an item and does what follows it.
func (manager *Manager) pmTurn(run *studioRun, pm *live, next item) {
	prompt := next.text
	if next.renew {
		prompt = studio.NotesPrompt(manager.notesPath(run.id))
	}
	if pm.opening != "" {
		prompt = pm.opening + "\n\n" + prompt
		pm.opening = ""
	}
	manager.mutex.Lock()
	if run.paused {
		run.queue = append([]item{next}, run.queue...)
		manager.mutex.Unlock()
		return
	}
	if next.doneTask != 0 {
		run.awaiting[next.doneTask] = awaitDelivered
	}
	if next.reminderTask != 0 {
		run.awaiting[next.reminderTask] = awaitReminded
	}
	track := &turnTrack{source: next.source, handover: next.handover}
	if !next.renew {
		run.current = track
	}
	manager.mutex.Unlock()
	finished, err := manager.turn(pm, prompt)
	manager.mutex.Lock()
	run.current = nil
	manager.mutex.Unlock()
	if manager.isEnded(pm) {
		if err != nil && !next.renew {
			manager.requeue(run, next)
		} else {
			manager.handled(next)
			manager.handedOver(run, pm, track, err)
		}
		return
	}
	manager.handled(next)
	manager.handedOver(run, pm, track, err)
	if err != nil {
		manager.conclude(pm, studio.SessionFailed, &studio.Event{Kind: studio.EventFailed, Summary: oneLine("PM 失敗："+err.Error(), studio.MaxSummaryChars)}, false)
		return
	}
	manager.mutex.Lock()
	run.lastInput = inputTokens(finished.Usage)
	manager.mutex.Unlock()
	if next.renew {
		manager.conclude(pm, studio.SessionDone, &studio.Event{Kind: studio.EventRenewed, Summary: "PM 寫好筆記，換新"}, false)
		return
	}
	manager.afterPMTurn(run)
}

// inputTokens is what a turn read: its input tokens, with the cache tokens when the input does not count them.
func inputTokens(usage *agent.Usage) int64 {
	if usage == nil {
		return 0
	}
	counts := []*int64{usage.InputTokens}
	if !usage.InputIncludesCache {
		counts = append(counts, usage.CacheReadTokens, usage.CacheWriteTokens)
	}
	total := int64(0)
	for _, count := range counts {
		if count != nil {
			total += *count
		}
	}
	return total
}

// handedOver tells the coordinator what the PM did in the turn that handled a handover, and the error of a turn that
// failed; other turns tell it nothing.
func (manager *Manager) handedOver(run *studioRun, pm *live, track *turnTrack, failure error) {
	if !track.handover {
		return
	}
	detail := studio.HandoverDetail{MessageID: track.source, Opened: track.opened, Sent: track.sent, Said: track.said}
	if failure != nil {
		detail.Failed = failure.Error()
	}
	if err := manager.answerHandover(pm, detail); err != nil {
		slog.WarnContext(manager.work(), "could not tell the coordinator what the PM did with a handover", "studio", run.id, "message", track.source, "error", err)
	}
}

// tracking adds what the PM did to the turn that runs in the studio of pm.
func (manager *Manager) tracking(pm *live, add func(*turnTrack)) {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	if run := manager.studios[pm.row.StudioID]; run != nil && run.current != nil && run.pm == pm {
		add(run.current)
	}
}

// sourceOf is the message the turn that runs in the studio of pm carries, 0 for none.
func (manager *Manager) sourceOf(pm *live) int64 {
	source := int64(0)
	manager.tracking(pm, func(track *turnTrack) { source = track.source })
	return source
}

// afterPMTurn reminds the PM once of each task whose worker ended without a report, and fails a task that stays without
// one after the turn that got the reminder.
func (manager *Manager) afterPMTurn(run *studioRun) {
	manager.mutex.Lock()
	pending := make(map[int64]awaitState, len(run.awaiting))
	for taskID, state := range run.awaiting {
		pending[taskID] = state
	}
	manager.mutex.Unlock()
	ids := make([]int64, 0, len(pending))
	for taskID := range pending {
		ids = append(ids, taskID)
	}
	slices.Sort(ids)
	failed := false
	for _, taskID := range ids {
		task, err := manager.deps.Repo.Task(manager.store(), taskID)
		if errors.Is(err, studio.ErrNotFound) || (err == nil && (task.ResultEventID != nil || task.Status.Ended())) {
			manager.forget(run, taskID)
			continue
		}
		if err != nil {
			slog.WarnContext(manager.work(), "could not read a studio task that waits for its report", "task", taskID, "error", err)
			continue
		}
		switch pending[taskID] {
		case awaitDelivered:
			reminder := item{text: studio.ReminderPrompt(task), reminderTask: taskID}
			manager.persist(run.id, &reminder)
			manager.mutex.Lock()
			run.awaiting[taskID] = awaitQueued
			run.queue = append(run.queue, reminder)
			manager.mutex.Unlock()
		case awaitReminded:
			manager.forget(run, taskID)
			ended, err := manager.deps.Repo.EndTask(manager.store(), taskID, studio.TaskFailed, studio.Event{
				StudioID: task.StudioID, Kind: studio.EventFailed, Summary: "沒有交回報", Notify: true, CreatedAt: manager.now(),
			}, manager.now())
			if err != nil {
				slog.WarnContext(manager.work(), "could not fail a studio task without a report", "task", taskID, "error", err)
			}
			failed = failed || ended
		}
	}
	if failed {
		manager.notify()
	}
}

func (manager *Manager) forget(run *studioRun, taskID int64) {
	manager.mutex.Lock()
	delete(run.awaiting, taskID)
	manager.mutex.Unlock()
}

func (manager *Manager) notesPath(studioID int64) string {
	folder, err := manager.folder(studioID)
	if err != nil {
		return studio.NotesFile
	}
	return filepath.Join(folder, studio.NotesFile)
}

// pmRetries and pmRetryWait are how often and how long apart a PM is opened again while the PM it replaces is still
// being ended.
const (
	pmRetries   = 25
	pmRetryWait = 200 * time.Millisecond
)

// openPM opens the PM of a studio with its opening prompt kept for its first turn.
func (manager *Manager) openPM(run *studioRun) (*live, error) {
	ctx := manager.store()
	config, err := manager.deps.Repo.Studio(ctx, run.id)
	if err != nil {
		return nil, err
	}
	var row studio.Session
	for attempt := 0; ; attempt++ {
		row, err = manager.deps.Repo.OpenSession(ctx, studio.NewSession{
			StudioID: run.id, Role: studio.RolePM, TaskText: "工作室 PM", Model: config.WindowModel, Effort: config.WindowEffort,
		}, manager.now())
		if !errors.Is(err, studio.ErrPMRunning) || attempt >= pmRetries {
			break
		}
		select {
		case <-manager.work().Done():
			return nil, ErrNotRunning
		case <-time.After(pmRetryWait):
		}
	}
	if err != nil {
		return nil, err
	}
	pm, opened, folder, err := manager.open(row, kindPM, nil, nil)
	if err != nil {
		return nil, err
	}
	var skills []string
	if found, err := manager.deps.Files.Skills(folder); err == nil {
		for _, skill := range found {
			if !slices.Contains(skills, skill.Ref.Folder) {
				skills = append(skills, skill.Ref.Folder)
			}
		}
	}
	tasks, err := manager.deps.Repo.Tasks(ctx, run.id)
	if err != nil {
		slog.WarnContext(ctx, "could not list the tasks of a studio for its PM", "studio", run.id, "error", err)
	}
	open := slices.DeleteFunc(tasks, func(task studio.Task) bool { return task.Status.Ended() })
	pm.opening = studio.PMOpeningPrompt(config.Name, skills, filepath.Join(folder, studio.NotesFile), open, manager.access(ctx, opened, folder))
	manager.record(pm, studio.EventStarted, "PM 開始")
	manager.mutex.Lock()
	run.pm = pm
	manager.mutex.Unlock()
	return pm, nil
}

// CheckRenewals runs the queue of each studio whose idle PM is due for renewal.
func (manager *Manager) CheckRenewals() {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	for _, run := range manager.studios {
		if manager.renewDue(run) || len(run.queue) > 0 {
			manager.pumpLocked(run)
		}
	}
}

// RestartPM stops the PM of a studio without stopping its workers; the next need opens a new one. False when the studio
// has no running PM.
func (manager *Manager) RestartPM(ctx context.Context, studioID int64) (bool, error) {
	if _, err := manager.deps.Repo.Studio(ctx, studioID); err != nil {
		return false, err
	}
	manager.mutex.Lock()
	pm := manager.runOf(studioID).pm
	manager.mutex.Unlock()
	if pm != nil {
		return manager.conclude(pm, studio.SessionStopped, &studio.Event{Kind: studio.EventStopped, Summary: "擁有者重開 PM"}, true), nil
	}
	sessions, err := manager.deps.Repo.Sessions(ctx, studioID)
	if err != nil {
		return false, err
	}
	stopped := false
	for _, row := range sessions {
		if row.Role == studio.RolePM && row.Running() {
			changed, err := manager.deps.Repo.EndSession(ctx, row.ID, studio.SessionStopped, &studio.Event{
				StudioID: studioID, SessionID: row.ID, Kind: studio.EventStopped, Summary: "擁有者重開 PM", CreatedAt: manager.now(),
			}, manager.now())
			if err != nil {
				return stopped, err
			}
			stopped = stopped || changed
		}
	}
	return stopped, nil
}

// RestartPMsOfProviders stops the PM of each studio that runs on one of the AI Providers, as RestartPM does; the workers
// keep running and the next need opens a new PM from the notes. It returns the ids of the studios whose PM was stopped.
func (manager *Manager) RestartPMsOfProviders(ctx context.Context, providerIDs map[int64]bool) ([]int64, error) {
	studios, err := manager.deps.Repo.Studios(ctx)
	if err != nil {
		return nil, err
	}
	var restarted []int64
	for _, config := range studios {
		if config.ProviderID == nil || !providerIDs[*config.ProviderID] {
			continue
		}
		stopped, err := manager.RestartPM(ctx, config.ID)
		if err != nil {
			return restarted, err
		}
		if stopped {
			restarted = append(restarted, config.ID)
		}
	}
	return restarted, nil
}

// ownTask is a task of the studio of a session; the refusal is the text the agent reads.
func (manager *Manager) ownTask(ctx context.Context, session *live, taskID int64) (studio.Task, string) {
	task, err := manager.deps.Repo.Task(ctx, taskID)
	if errors.Is(err, studio.ErrNotFound) || (err == nil && task.StudioID != session.row.StudioID) {
		return studio.Task{}, fmt.Sprintf("錯誤：這個工作室沒有任務 #%d。", taskID)
	}
	if err != nil {
		return studio.Task{}, "錯誤：讀不到任務：" + err.Error()
	}
	return task, ""
}

func (manager *Manager) pmClosed(session *live) string {
	if manager.isEnded(session) {
		return "錯誤：這個 PM 已經結束。"
	}
	return ""
}

// say is studio_say of a PM. What it says in the turn of a handover goes back to the coordinator with that turn; an
// answer to another handover, named by its number, goes back at once.
func (manager *Manager) say(ctx context.Context, pm *live, arguments mcp.StudioSayArguments) string {
	if refusal := manager.pmClosed(pm); refusal != "" {
		return refusal
	}
	body, err := studio.CleanMessage(arguments.Body)
	if err != nil {
		return "錯誤：" + err.Error() + "。"
	}
	ids, err := studio.CleanTaskIDs(arguments.TaskIDs)
	if err != nil {
		return "錯誤：" + err.Error() + "。"
	}
	for _, id := range ids {
		if _, refusal := manager.ownTask(ctx, pm, id); refusal != "" {
			return refusal
		}
	}
	if refusal := manager.handoverRefusal(ctx, pm, arguments.HandoverID); refusal != "" {
		return refusal
	}
	if _, err := manager.deps.Repo.AppendMessage(context.WithoutCancel(ctx), studio.Message{
		StudioID: pm.row.StudioID, Role: studio.MessagePM, Body: body, TaskIDs: ids, CreatedAt: manager.now(),
	}); err != nil {
		return "錯誤：訊息沒有存進去：" + err.Error()
	}
	source, handover, later := int64(0), false, arguments.HandoverID != 0
	manager.tracking(pm, func(track *turnTrack) {
		source, handover = track.source, track.handover
		later = later && (!handover || source != arguments.HandoverID)
		if !later {
			track.said = append(track.said, body)
		}
	})
	switch {
	case later:
		if err := manager.answerHandover(pm, studio.HandoverDetail{MessageID: arguments.HandoverID, Said: []string{body}, Later: true}); err != nil {
			return "錯誤：已顯示在工作室對話，但沒有送回協調者，請再說一次：" + err.Error()
		}
		return "已顯示在工作室對話，也送回協調者轉告擁有者。"
	case handover:
		return "已顯示給擁有者，回合結束後也會送回協調者。"
	case source != 0:
		return "已顯示給擁有者。"
	}
	return "已顯示在工作室對話，擁有者在主場不會收到。這則是在回答協調者轉交的事時，帶 handover_id 再說一次；任務的問題與回報另外會通知他，不用再說。"
}

// handoverRefusal is why studio_say cannot answer a handover: id is not a handover of the PM's studio; empty for 0.
func (manager *Manager) handoverRefusal(ctx context.Context, pm *live, id int64) string {
	if id == 0 {
		return ""
	}
	known, err := manager.deps.Repo.HasHandover(ctx, pm.row.StudioID, id)
	if err != nil {
		return "錯誤：讀不到轉交：" + err.Error()
	}
	if !known {
		return fmt.Sprintf("錯誤：這個工作室沒有協調者轉交 #%d。", id)
	}
	return ""
}

// answerHandover tells the coordinator what the PM did with a handover.
func (manager *Manager) answerHandover(pm *live, detail studio.HandoverDetail) error {
	text := detail.JSON()
	if _, err := manager.deps.Repo.AppendEvent(manager.store(), studio.Event{
		StudioID: pm.row.StudioID, SessionID: pm.row.ID, Kind: studio.EventHandover, Summary: studio.HandoverSummary(detail), DetailJSON: &text, Notify: true, CreatedAt: manager.now(),
	}); err != nil {
		return err
	}
	manager.notify()
	return nil
}

// taskNew is studio_task_new of a PM.
func (manager *Manager) taskNew(ctx context.Context, pm *live, arguments mcp.StudioTaskNewArguments) string {
	if refusal := manager.pmClosed(pm); refusal != "" {
		return refusal
	}
	draft, err := studio.NewTask{
		StudioID: pm.row.StudioID, Title: trimmed(arguments.Title), TaskText: arguments.Task, Model: trimmed(arguments.Model), Effort: trimmed(arguments.Effort),
		SourceMessageID: manager.sourceOf(pm),
	}.Clean()
	if err != nil {
		return "錯誤：" + err.Error() + "。"
	}
	if err := manager.checkModel(ctx, optional(draft.Model), optional(draft.Effort)); err != nil {
		return "錯誤：" + err.Error() + "。"
	}
	task, err := manager.deps.Repo.CreateTask(context.WithoutCancel(ctx), draft, pm.row.ID, manager.now())
	if err != nil {
		return "錯誤：開不了任務：" + err.Error()
	}
	manager.startQueued(pm.row.StudioID)
	if current, err := manager.deps.Repo.Task(context.WithoutCancel(ctx), task.ID); err == nil {
		task = current
	}
	manager.tracking(pm, func(track *turnTrack) { track.opened = append(track.opened, studio.RefOf(task)) })
	if task.Status == studio.TaskQueued {
		return fmt.Sprintf("已開任務 #%d「%s」，名額滿了，排隊中；前面的任務結束就會開始。", task.ID, task.Title)
	}
	return fmt.Sprintf("已開任務 #%d「%s」，worker 已開始；它的事件會主動推給你。", task.ID, task.Title)
}

// taskSend is studio_task_send of a PM.
func (manager *Manager) taskSend(ctx context.Context, pm *live, arguments mcp.StudioTaskSendArguments) string {
	if refusal := manager.pmClosed(pm); refusal != "" {
		return refusal
	}
	message, err := studio.CleanOwnerToTask(arguments.Message)
	if err != nil {
		return "錯誤：" + err.Error() + "。"
	}
	ids, err := studio.CleanQuotedOwner(arguments.OwnerMessageIDs)
	if err != nil {
		return "錯誤：" + err.Error() + "。"
	}
	task, refusal := manager.ownTask(ctx, pm, arguments.TaskID)
	if refusal != "" {
		return refusal
	}
	quoted, err := manager.deps.Repo.OwnerMessages(ctx, pm.row.StudioID, ids)
	if err != nil {
		return "錯誤：讀不到擁有者的訊息：" + err.Error()
	}
	if len(quoted) != len(ids) {
		return "錯誤：" + studio.ErrQuotedOwner.Error() + "。"
	}
	var answer *studio.AnswerDraft
	if answersQuestion(task, quoted) {
		answer = &studio.AnswerDraft{TaskID: task.ID, Summary: "擁有者在對話裡回答（PM 附上原話）"}
	}
	sent, _, err := manager.sendWorker(context.WithoutCancel(ctx), task, studio.PMWordsPrompt(untrusted.Of(message), quoted), answer)
	if err != nil {
		return fmt.Sprintf("錯誤：任務 #%d：%s。", task.ID, err.Error())
	}
	manager.tracking(pm, func(track *turnTrack) { track.sent = append(track.sent, studio.RefOf(sent)) })
	if sent.Status == studio.TaskNeedsYou {
		return fmt.Sprintf("已轉給任務 #%d 的 worker。它的問題還在等擁有者回答：沒有附上擁有者在問題之後、在這個工作室說的原話；主場的話和你的話都不算回答，擁有者要到 Mini App 或控制台回答。", task.ID)
	}
	return fmt.Sprintf("已轉給任務 #%d 的 worker。", task.ID)
}

// answersQuestion reports whether an owner message of quoted answers the question of the task: one the owner said in the
// studio after it was asked. One copied from the main conversation never does.
func answersQuestion(task studio.Task, quoted []studio.Message) bool {
	return task.AskedAt != nil && slices.ContainsFunc(quoted, func(owner studio.Message) bool {
		return owner.HomeMessageID == nil && owner.Said().After(*task.AskedAt)
	})
}

// report is studio_report of a PM.
func (manager *Manager) report(ctx context.Context, pm *live, arguments mcp.StudioReportArguments) string {
	if refusal := manager.pmClosed(pm); refusal != "" {
		return refusal
	}
	task, refusal := manager.ownTask(ctx, pm, arguments.TaskID)
	if refusal != "" {
		return refusal
	}
	if task.ResultEventID != nil {
		return fmt.Sprintf("錯誤：任務 #%d 已經交過回報。", task.ID)
	}
	running, err := manager.workerRunning(ctx, task)
	if err != nil {
		return "錯誤：讀不到任務的 worker：" + err.Error()
	}
	if task.StartedAt == nil || running {
		return fmt.Sprintf("錯誤：任務 #%d 的 worker 還沒結束，等它推 done 事件再交回報。", task.ID)
	}
	if refusal := reportRefusal(task); refusal != "" {
		return refusal
	}
	cleaned, err := studio.Report{
		Conclusion: arguments.Conclusion, Summary: arguments.Summary, Blocker: arguments.Blocker, NeedsDecision: arguments.NeedsDecision, Evidence: arguments.Evidence,
	}.Clean()
	if err != nil {
		return "錯誤：" + err.Error() + "。請改短後再交一次，不會幫你截斷。"
	}
	text := cleaned.JSON()
	stored, err := manager.deps.Repo.ReportTask(context.WithoutCancel(ctx), task.ID, studio.Event{
		StudioID: pm.row.StudioID, SessionID: pm.row.ID, Kind: studio.EventReport, Summary: cleaned.Conclusion, ReportJSON: &text,
		NeedsDecision: cleaned.NeedsDecision, Notify: true, CreatedAt: manager.now(),
	}, manager.now())
	if err != nil {
		slog.WarnContext(ctx, "could not store a studio report", "task", task.ID, "error", err)
		return "錯誤：回報沒有存進去，請再交一次。"
	}
	if !stored {
		return fmt.Sprintf("錯誤：任務 #%d 已經交過回報。", task.ID)
	}
	manager.mutex.Lock()
	delete(manager.runOf(pm.row.StudioID).awaiting, task.ID)
	manager.mutex.Unlock()
	manager.notify()
	return fmt.Sprintf("任務 #%d 的回報已收到，已轉給協調者；任務等擁有者看過後標完成。", task.ID)
}

// reportRefusal is why a task whose worker is not running takes no report, empty when it waits for one: a task that
// waits for the owner's answer, and a task that has ended (failed, stopped or interrupted by a restart).
func reportRefusal(task studio.Task) string {
	switch {
	case task.Status == studio.TaskNeedsYou:
		return fmt.Sprintf("錯誤：任務 #%d 在等擁有者回答，不收回報；等擁有者回答、worker 做完推 done 之後再交。", task.ID)
	case task.Status == studio.TaskStopped:
		return fmt.Sprintf("錯誤：任務 #%d 已經結束（被停止），不收回報。", task.ID)
	case task.Status.Ended():
		return fmt.Sprintf("錯誤：任務 #%d 已經結束（失敗或被程式重啟中斷），不收回報；擁有者接續後，等新的 worker 做完再交。", task.ID)
	case task.Status != studio.TaskRunning:
		return fmt.Sprintf("錯誤：任務 #%d 現在不收回報。", task.ID)
	}
	return ""
}

// workerRunning tells whether the worker of a task has not ended.
func (manager *Manager) workerRunning(ctx context.Context, task studio.Task) (bool, error) {
	sessions, err := manager.deps.Repo.TaskSessions(ctx, task.ID)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(sessions, func(row studio.Session) bool { return row.Running() }), nil
}
