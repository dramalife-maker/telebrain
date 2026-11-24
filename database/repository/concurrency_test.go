package repository

import (
	"sync"
	"testing"

	"telebrain/domain/todo"
)

// Feature: 資料庫並發寫入
//
//	Scenario: 多個先讀後寫的交易同時更新同一列時彼此等待，不會回 database is locked（go-db-hardening: Concurrent writers wait instead of failing）
//	  Given 一個待辦類型
//	  When 10 個 goroutine 同時以 TodoTypeRepository.Update 更新它的排序
//	  Then 全部沒有錯誤，類型仍存在且排序是 0 到 9 其中之一
func Test_TodoTypeRepository_ConcurrentUpdates_DoNotFailWithLocked(t *testing.T) {
	ctx, _, _, types := newTodoFixture(t)
	id, err := types.Add(ctx, "工作")
	if err != nil {
		t.Fatal(err)
	}
	const workers = 10
	errs := make([]error, workers)
	var group sync.WaitGroup
	for worker := range workers {
		group.Add(1)
		go func() {
			defer group.Done()
			order := int64(worker)
			errs[worker] = types.Update(ctx, id, todo.TypeUpdate{SortOrder: &order})
		}()
	}
	group.Wait()

	listed, listErr := types.List(ctx)
	for worker, workerErr := range errs {
		if workerErr != nil {
			t.Fatalf("worker %d: %v", worker, workerErr)
		}
	}
	if listErr != nil || len(listed) != 1 || listed[0].SortOrder < 0 || listed[0].SortOrder >= workers {
		t.Fatalf("listed %+v, err %v", listed, listErr)
	}
}
