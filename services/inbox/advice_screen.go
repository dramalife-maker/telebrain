package inbox

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	domain "telebrain/domain/inbox"
	"telebrain/domain/untrusted"
)

// Screener runs the screening turn of unaddressed group messages and returns the raw answer of the agent.
type Screener interface {
	// Screen judges the numbered messages of prompt, from domain.BuildScreenPrompt.
	Screen(ctx context.Context, prompt string) (string, error)
}

// screenTopic is the rows of one chat/topic of the window, oldest first, and those of them waiting for screening.
type screenTopic struct {
	key     string
	records []domain.Record
	pending []domain.Record
}

// verdicts returns the screening verdicts that are still kept; none without a verdict repository.
func (runner *AdviceRunner) verdicts(ctx context.Context, now time.Time) (map[domain.ScreenKey]bool, error) {
	if runner.Screens == nil {
		return nil, nil
	}
	return runner.Screens.ListScreenVerdicts(ctx, now.Add(-domain.ScreenVerdictRetention))
}

// eligibleRecords is records without the unaddressed group messages that are not judged relevant.
func (runner *AdviceRunner) eligibleRecords(ctx context.Context, records []domain.Record, now time.Time) ([]domain.Record, error) {
	verdicts, err := runner.verdicts(ctx, now)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(records), func(record domain.Record) bool { return !domain.Eligible(record, verdicts) }), nil
}

// screen judges the unaddressed group messages of the whitelisted chats from the last 24 hours that have no verdict:
// at most domain.MaxScreenPerTick turns, each over the oldest pending messages of one chat/topic, the topic whose oldest
// pending message is oldest first, after the topics whose last turn ended without an answer. A turn that fails or
// answers unreadably stores nothing and does not fail the tick.
func (runner *AdviceRunner) screen(ctx context.Context, whitelist []int64, now time.Time) error {
	if runner.Screener == nil || runner.Screens == nil {
		return nil
	}
	if _, err := runner.Screens.PruneScreenVerdicts(ctx, now.Add(-domain.ScreenVerdictRetention)); err != nil {
		return err
	}
	window, err := runner.Store.Window(now.Add(-adviceWindow), now)
	if err != nil {
		return err
	}
	verdicts, err := runner.verdicts(ctx, now)
	if err != nil {
		return err
	}
	topics := map[string]*screenTopic{}
	var order []*screenTopic
	for _, record := range window {
		if !slices.Contains(whitelist, record.ChatID) {
			continue
		}
		key := fmt.Sprintf("%d/%s", record.ChatID, record.ThreadKey())
		topic, found := topics[key]
		if !found {
			topic = &screenTopic{key: key}
			topics[key] = topic
			order = append(order, topic)
		}
		topic.records = append(topic.records, record)
	}
	var due []*screenTopic
	for _, topic := range order {
		slices.SortStableFunc(topic.records, compareRecordOrder)
		for _, record := range topic.records {
			if domain.ScreenPending(record, verdicts) {
				topic.pending = append(topic.pending, record)
			}
		}
		if len(topic.pending) > 0 {
			due = append(due, topic)
		}
	}
	slices.SortStableFunc(due, func(left, right *screenTopic) int {
		if runner.screenUnanswered[left.key] != runner.screenUnanswered[right.key] {
			if runner.screenUnanswered[left.key] {
				return 1
			}
			return -1
		}
		return cmp.Compare(left.pending[0].Date, right.pending[0].Date)
	})
	for _, topic := range due[:min(len(due), domain.MaxScreenPerTick)] {
		if err := runner.screenOne(ctx, topic); err != nil {
			return err
		}
	}
	return nil
}

// screenOne runs one screening turn over the oldest pending messages of a topic and stores the verdicts. A number the
// readable answer leaves out is not relevant; the third unreadable answer over the same first message stores the batch
// as not relevant. A turn that ends without an answer (an error, or no text) stores nothing, counts towards nothing and
// puts the topic behind the others in the next ticks.
func (runner *AdviceRunner) screenOne(ctx context.Context, topic *screenTopic) error {
	targets := topic.pending[:min(len(topic.pending), domain.MaxScreenBatch)]
	first := slices.IndexFunc(topic.records, func(record domain.Record) bool { return record.MessageID == targets[0].MessageID })
	earlier := topic.records[max(first-domain.MaxScreenContext, 0):max(first, 0)]
	raw, err := runner.Screener.Screen(ctx, domain.BuildScreenPrompt(targets, earlier))
	if err != nil || strings.TrimSpace(raw) == "" {
		if err == nil {
			err = errors.New("the screening turn gave no answer")
		}
		if runner.screenUnanswered == nil {
			runner.screenUnanswered = map[string]bool{}
		}
		runner.screenUnanswered[topic.key] = true
		slog.WarnContext(ctx, "inbox screening ended without an answer", "chat_id", targets[0].ChatID, "messages", len(targets), "error", err)
		return nil
	}
	delete(runner.screenUnanswered, topic.key)
	var found map[int]bool
	readable := false
	if err == nil {
		found, readable = domain.ParseScreenAnswer(raw, len(targets))
		if !readable {
			err = fmt.Errorf("screening answer is unreadable: %q", truncateRunes(untrusted.Sanitize(raw), answerLimit))
		}
	}
	failure := fmt.Sprintf("%d/%s/%d", targets[0].ChatID, targets[0].ThreadKey(), targets[0].MessageID)
	if err != nil {
		if runner.screenFailures == nil {
			runner.screenFailures = map[string]int{}
		}
		runner.screenFailures[failure]++
		if runner.screenFailures[failure] < domain.MaxScreenFailures {
			slog.WarnContext(ctx, "inbox screening failed", "chat_id", targets[0].ChatID, "messages", len(targets), "error", err)
			return nil
		}
		slog.ErrorContext(ctx, "inbox screening failed for good, the messages count as not relevant", "chat_id", targets[0].ChatID, "messages", len(targets), "error", err)
		found = nil
	}
	delete(runner.screenFailures, failure)
	verdicts := make([]domain.ScreenVerdict, 0, len(targets))
	relevant := 0
	for index, record := range targets {
		verdict := domain.ScreenVerdict{Key: record.KeyOf(), Relevant: found[index+1]}
		if verdict.Relevant {
			relevant++
		}
		verdicts = append(verdicts, verdict)
	}
	slog.InfoContext(ctx, "inbox screening judged messages", "chat_id", targets[0].ChatID, "messages", len(targets), "relevant", relevant)
	return runner.Screens.RecordScreenVerdicts(ctx, verdicts, runner.Now())
}
