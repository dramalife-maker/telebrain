package studio

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/domain/agent"
	studiodomain "telebrain/domain/studio"
)

// batchRepo records the batches of output lines; a session in refuse makes a batch fail as a deleted session would.
type batchRepo struct {
	studiodomain.Repository
	mutex   sync.Mutex
	batches [][]studiodomain.LogEntry
	singles []studiodomain.LogEntry
	refuse  int64
}

func (repo *batchRepo) AppendLogs(_ context.Context, entries []studiodomain.LogEntry) ([]studiodomain.LogEntry, error) {
	repo.mutex.Lock()
	defer repo.mutex.Unlock()
	for _, entry := range entries {
		if entry.SessionID == repo.refuse {
			return nil, studiodomain.ErrNotFound
		}
	}
	repo.batches = append(repo.batches, entries)
	return entries, nil
}

func (repo *batchRepo) AppendLog(_ context.Context, entry studiodomain.LogEntry) (studiodomain.LogEntry, error) {
	repo.mutex.Lock()
	defer repo.mutex.Unlock()
	if entry.SessionID == repo.refuse {
		return studiodomain.LogEntry{}, studiodomain.ErrNotFound
	}
	repo.singles = append(repo.singles, entry)
	return entry, nil
}

func (repo *batchRepo) counts() (int, int) {
	repo.mutex.Lock()
	defer repo.mutex.Unlock()
	return len(repo.batches), len(repo.singles)
}

// Feature: worker 輸出批次寫入
//
//	Scenario: worker 串流的文字與工具呼叫交給批次寫入，回合結束的 flush 一次寫完；沒有 flush 時 400ms 內寫；滿 50 行立刻寫；整批被拒時逐行寫、跳過被拒的行
//	  Given 一個沒有啟動的 manager 與記錄批次的資料庫
//	  When 兩個 session 寫文字與工具呼叫後 flush；寫一行不 flush；連寫 50 行；一批含被拒的 session
//	  Then flush 回來時兩行在同一批（子 worker 的工具呼叫先到，worker 的文字在 flush 時才交出）；那一行在一秒內寫入；50 行在 add 回來時已寫入；被拒時其餘行逐行寫入
//
// spectra-scenario: studios / Worker output is shown live and kept for 7 days
func Test_LogWriter_BatchesLines(t *testing.T) {
	repo := &batchRepo{refuse: 9}
	manager := NewManager(Dependencies{Repo: repo, Now: func() time.Time { return time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC) }}, Options{})
	worker, sub := newLogBuffer(manager, 1), newLogBuffer(manager, 2)

	worker.add(agent.Event{Kind: agent.EventText, Text: "讀 TODO"})
	sub.add(agent.Event{Kind: agent.EventTool, ToolTitle: "Read TODO.md"})
	worker.flush()
	batches, _ := repo.counts()
	if batches != 1 || len(repo.batches[0]) != 2 || repo.batches[0][0].Kind != studiodomain.LogTool || repo.batches[0][1].Body != "讀 TODO" {
		t.Fatalf("after flush %d batches %+v", batches, repo.batches)
	}

	worker.add(agent.Event{Kind: agent.EventTool, ToolTitle: "Grep"})
	deadline := time.Now().Add(time.Second)
	for batches, _ = repo.counts(); batches < 2 && time.Now().Before(deadline); batches, _ = repo.counts() {
		time.Sleep(20 * time.Millisecond)
	}
	if batches != 2 {
		t.Fatalf("the timer wrote %d batches", batches)
	}

	for index := range logBatchLines {
		worker.write(studiodomain.LogText, strings.Repeat("字", index+1))
	}
	if batches, _ = repo.counts(); batches != 3 || len(repo.batches[2]) != logBatchLines {
		t.Fatalf("a full batch was not written at once: %d", batches)
	}

	refused := newLogBuffer(manager, 9)
	worker.write(studiodomain.LogText, "一")
	refused.write(studiodomain.LogText, "被刪掉的 session")
	worker.flush()
	if batches, singles := repo.counts(); batches != 3 || singles != 1 || repo.singles[0].Body != "一" {
		t.Fatalf("batches %d, singles %+v", batches, repo.singles)
	}
}
