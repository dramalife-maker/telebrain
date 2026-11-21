package repository

import (
	"fmt"
	"sync"
	"testing"

	settingsdomain "telebrain/domain/settings"
)

// Feature: 設定讀取是一致的快照
//
//	Scenario: 並發儲存時讀到的設定不會混合新舊兩次儲存（go-db-hardening: Settings load is a consistent snapshot）
//	  Given 設定 A（MCP 埠 9100、兩個允許的聊天）與設定 B（MCP 埠 9200、一個允許的聊天）
//	  When 一個 goroutine 反覆交替儲存 A 與 B，同時三個 goroutine 反覆讀取
//	  Then 每次讀取都成功，且不是「9100 加兩個聊天」就是「9200 加一個聊天」，沒有混合
func Test_SettingsRepository_ConcurrentSaveAndLoad_NeverMixesSaves(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	configA := buildStoredConfig()
	configB := buildStoredConfig()
	configB.MCP.Port = 9200
	configB.Chat.Allowed = map[int64]settingsdomain.ChatAccess{1001: {UserIDs: []int64{1001}}}
	if err := repository.Save(ctx, configA); err != nil {
		t.Fatal(err)
	}
	const rounds = 150
	failures := make(chan string, 4*rounds)
	var group sync.WaitGroup
	group.Add(1)
	go func() {
		defer group.Done()
		for round := range rounds {
			config := configA
			if round%2 == 1 {
				config = configB
			}
			if err := repository.Save(ctx, config); err != nil {
				failures <- "save: " + err.Error()
			}
		}
	}()
	for range 3 {
		group.Add(1)
		go func() {
			defer group.Done()
			for range rounds {
				result, err := repository.Load(ctx)
				switch {
				case err != nil:
					failures <- "load: " + err.Error()
				case result.State != settingsdomain.LoadStateLoaded:
					failures <- fmt.Sprintf("load state %d: %s", result.State, result.Reason)
				case !isWholeSave(result.Config):
					failures <- "mixed settings"
				}
			}
		}()
	}
	group.Wait()
	close(failures)

	for failure := range failures {
		t.Fatal(failure)
	}
}

// isWholeSave reports whether config is exactly settings A (port 9100, two chats) or exactly B (port 9200, one chat).
func isWholeSave(config settingsdomain.Config) bool {
	chats := len(config.Chat.Allowed)
	return (config.MCP.Port == 9100 && chats == 2) || (config.MCP.Port == 9200 && chats == 1)
}
