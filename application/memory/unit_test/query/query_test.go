package query_test

import (
	"slices"
	"testing"
	"time"

	"telebrain/application/memory/query"
	"telebrain/application/memory/unit_test/fake"
	"telebrain/domain/memory"
)

// Feature: 記憶查詢排除習慣
//
//	Scenario: 排除習慣的查詢不含「習慣」標籤的記憶，一般查詢照舊
//	  Given 一筆習慣與一筆一般記憶
//	  When 兩種方式查詢
//	  Then 排除版只有一般記憶
func Test_ListActiveMemories_CanLeaveOutTheHabits(t *testing.T) {
	repository := fake.NewMemories()
	for _, stored := range []memory.Memory{{Content: "習慣一", Tag: memory.TagHabit}, {Content: "一般", Tag: "ProjectX"}} {
		if _, err := repository.Insert(t.Context(), stored, time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	list := query.NewListActiveMemories(repository, time.Now)
	contents := func(memories []memory.Memory) (all []string) {
		for _, stored := range memories {
			all = append(all, stored.Content)
		}
		return all
	}

	every, everyErr := list.Handle(t.Context(), memory.Scope{})
	without, withoutErr := list.HandleWithoutHabits(t.Context(), memory.Scope{})

	if everyErr != nil || withoutErr != nil || !slices.Equal(contents(every), []string{"習慣一", "一般"}) || !slices.Equal(contents(without), []string{"一般"}) {
		t.Fatalf("all %v %v, without %v %v", contents(every), everyErr, contents(without), withoutErr)
	}
}
