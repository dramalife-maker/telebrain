package repository

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"telebrain/domain/inbox"

	"gorm.io/gorm"
)

// recordDecision writes what the owner did with an advice, taking the source chat from the advice; it must run in the
// transaction of the action, after the action changed the advice. A nil detail stores NULL.
func recordDecision(tx *gorm.DB, adviceID int64, action inbox.DecisionAction, detail any, at time.Time) error {
	var encoded *string
	if detail != nil {
		text, err := json.Marshal(detail)
		if err != nil {
			return fmt.Errorf("encode the detail of a decision: %w", err)
		}
		value := string(text)
		encoded = &value
	}
	err := tx.Exec(`INSERT INTO inbox_owner_decisions (advice_id, source_chat_id, source_chat_title, action, detail, created_at)
		SELECT id, source_chat_id, source_chat_title, ?, ?, ? FROM inbox_advice_batches WHERE id = ?`, action, encoded, stamp(at), adviceID).Error
	if err != nil {
		return fmt.Errorf("record the %s decision on advice %d: %w", action, adviceID, err)
	}
	return nil
}

// reasonDetail is the detail of a dismiss or restore record: {"reason": ...}, or nil (NULL) for reason unknown.
func reasonDetail(reason *inbox.DismissReason) any {
	if reason == nil {
		return nil
	}
	return map[string]inbox.DismissReason{"reason": *reason}
}

// dismissedReason is the reason of the dismissal a restore undoes: the newest of the dismiss, restore and memo records
// of an advice when that one is a dismiss; nil when it is not, has no reason, or no record is left.
func dismissedReason(tx *gorm.DB, adviceID int64) (*inbox.DismissReason, error) {
	var rows []struct{ Reason *string }
	err := tx.Raw(`SELECT CASE WHEN action = ? THEN json_extract(detail, '$.reason') END AS reason FROM inbox_owner_decisions
		WHERE advice_id = ? AND action IN (?, ?, ?) ORDER BY created_at DESC, id DESC LIMIT 1`,
		inbox.DecisionDismiss, adviceID, inbox.DecisionDismiss, inbox.DecisionRestore, inbox.DecisionMemo).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read the dismiss reason of advice %d: %w", adviceID, err)
	}
	if len(rows) == 0 || rows[0].Reason == nil {
		return nil, nil
	}
	if reason := inbox.DismissReason(*rows[0].Reason); reason.Valid() {
		return &reason, nil
	}
	return nil, nil
}

// kindIn is the kind of the stored suggestion of an advice; action when there is none to read.
func kindIn(tx *gorm.DB, adviceID int64) (inbox.AdviceKind, error) {
	var results []*string
	if err := tx.Raw(`SELECT result_json FROM inbox_advice_batches WHERE id = ?`, adviceID).Scan(&results).Error; err != nil {
		return "", fmt.Errorf("read the kind of advice %d: %w", adviceID, err)
	}
	if len(results) > 0 && isInformational(results[0]) {
		return inbox.KindFYI, nil
	}
	return inbox.KindAction, nil
}

func recordKindChange(tx *gorm.DB, adviceID int64, from, to inbox.AdviceKind, at time.Time) error {
	if from == to {
		return nil
	}
	return recordDecision(tx, adviceID, inbox.DecisionKind, map[string]inbox.AdviceKind{"from": from, "to": to}, at)
}

// recordAnswers records one answer decision for every question of resultJSON whose answer differs between the stored
// answers, before and after.
func recordAnswers(tx *gorm.DB, adviceID int64, resultJSON, before, after *string, at time.Time) error {
	answersOf := func(stored *string) map[string]string {
		answers := map[string]string{}
		if stored != nil {
			_ = json.Unmarshal([]byte(*stored), &answers)
		}
		return answers
	}
	var suggestion inbox.AdviceAnalysisResult
	if resultJSON != nil {
		_ = json.Unmarshal([]byte(*resultJSON), &suggestion)
	}
	previous, current := answersOf(before), answersOf(after)
	for index, question := range suggestion.Questions {
		key := strconv.Itoa(index)
		answer, answered := current[key]
		if !answered || answer == previous[key] {
			continue
		}
		detail := map[string]string{
			"question": cutRunes(question, inbox.MaxDecisionAnswerChars), "answer": cutRunes(answer, inbox.MaxDecisionAnswerChars),
		}
		if err := recordDecision(tx, adviceID, inbox.DecisionAnswer, detail, at); err != nil {
			return err
		}
	}
	return nil
}

// cutRunes is the first limit characters of text.
func cutRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}
