package inbox_test

import (
	"io"
	"path/filepath"
	"testing"
	"time"

	inboxcommand "telebrain/application/inbox/command"
	"telebrain/cmd/rdbms/migrate"
	"telebrain/database/repository"
	domain "telebrain/domain/inbox"
	"telebrain/services/inbox"

	"pkg/rdbms"
)

// Feature: 候選加入待辦的標題
//
//	Scenario: 標題是候選標題或乾淨的退路，內文維持原格式（inbox-candidate-title: Todos from candidates use the title or a clean fallback）
//	  Given 有標題、沒標題、連聊天名稱都沒有的候選
//	  When 加入待辦
//	  Then 待辦標題分別是候選標題、「設計群 的訊息」、「收件匣訊息」；內文仍是 [inbox] 格式的原始訊息
//
// spectra-scenario: inbox-candidate-title / Candidate with title
// spectra-scenario: inbox-candidate-title / Candidate without title
// spectra-scenario: inbox-candidate-title / No chat title either
func Test_AddCandidate_TitlesTheTodo_Table(t *testing.T) {
	tests := []struct {
		name      string
		title     *string
		chatTitle *string
		want      string
	}{
		{"with a title", str("確認明天會議改 3 點"), str("設計群"), "確認明天會議改 3 點"},
		{"without a title", nil, str("設計群"), "設計群 的訊息"},
		{"no chat title either", nil, nil, "收件匣訊息"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db, err := rdbms.Open(t.Context(), filepath.Join(t.TempDir(), "title.db"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = rdbms.Close(db) })
			if err := migrate.Run(t.Context(), db, io.Discard); err != nil {
				t.Fatal(err)
			}
			candidates := repository.NewInboxCandidateRepository(db)
			store := inbox.NewStore(inbox.Root(t.TempDir()))
			record := domain.Record{Direction: domain.In, ChatID: -100123, MessageID: 5, ChatTitle: test.chatTitle, Text: str("明天會議改 3 點可以嗎"), Date: "2026-11-22T13:00:00+08:00"}
			if _, err := store.Append(record); err != nil {
				t.Fatal(err)
			}
			found := domain.NewCandidateOf(record, domain.ChatTitleOf(record))
			found.Title = test.title
			candidate, err := candidates.Ensure(t.Context(), found, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			sink, todos := newMytodo(&finderFake{})

			_, err = inboxcommand.NewAddCandidate(candidates, store, sink, time.Now).Handle(t.Context(), candidate.ID)

			stored, getErr := todos.Get(t.Context(), 1)
			if err != nil || getErr != nil || stored.Title != test.want || stored.Content != domain.RecordOrigin(record) {
				t.Fatalf("title %q content %q, %v %v", stored.Title, stored.Content, err, getErr)
			}
		})
	}
}
