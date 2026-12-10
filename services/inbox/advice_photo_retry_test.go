package inbox_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	domain "telebrain/domain/inbox"
	"telebrain/services/inbox"
	"telebrain/services/telegram"
)

// Feature: 建議批次的照片
//
//	Scenario: 帳號還沒連上時分析延後，下一次連上後帶圖分析（inbox-advice-images: Photos of an advice batch are downloaded within bounds）
//	  Given 帶照片的批次，第一次下載時帳號沒有連線
//	  When tick，帳號連上後 10 分鐘再 tick
//	  Then 第一次沒有分析、沒有送出；第二次帶著照片分析並送出
func Test_AdviceRunner_Photos_WaitsForTheAccount(t *testing.T) {
	fixture := newAdviceFixture(t)
	account, _ := fixture.withPhotos(t)
	account.offline = true
	fixture.media(t, 505, 30, "photo")

	early := fixture.tick(t)
	turnsOffline := len(fixture.script.photos)
	account.offline = false
	fixture.now = fixture.now.Add(10 * time.Minute)
	later := fixture.tick(t)

	if early != 0 || turnsOffline != 0 || later != 1 || len(fixture.script.photos) != 1 {
		t.Fatalf("delivered %d then %d, turns %d then %d", early, later, turnsOffline, len(fixture.script.photos))
	}
	if loaded, missing := loadedIDs(fixture.script.photos[0]); !slices.Equal(loaded, []int64{505}) || len(missing) != 0 {
		t.Fatalf("loaded %v, missing %v", loaded, missing)
	}
}

// Feature: 建議批次的照片
//
//	Scenario: 帳號一直沒連上，用完嘗試次數後不帶圖分析（inbox-advice-images: Photos of an advice batch are downloaded within bounds）
//	  Given 帶照片的批次，帳號一直沒有連線
//	  When 每 10 分鐘 tick 一次，共三次
//	  Then 前兩次沒有分析；第三次分析並送出，照片列為未載入
//
// spectra-scenario: inbox-advice-images / Account offline
func Test_AdviceRunner_Photos_AnalysesWithoutThemOnTheLastAttempt(t *testing.T) {
	fixture := newAdviceFixture(t)
	account, _ := fixture.withPhotos(t)
	account.offline = true
	fixture.media(t, 505, 30, "photo")

	var turns []int
	for range 3 {
		fixture.tick(t)
		turns = append(turns, len(fixture.script.photos))
		fixture.now = fixture.now.Add(10 * time.Minute)
	}

	if !slices.Equal(turns, []int{0, 0, 1}) {
		t.Fatalf("turns after each tick = %v", turns)
	}
	if loaded, missing := loadedIDs(fixture.script.photos[0]); len(loaded) != 0 || !slices.Equal(missing, []int64{505}) {
		t.Fatalf("loaded %v, missing %v", loaded, missing)
	}
}

// groupWithANewPhoto delivers an advice, then lets another photo arrive in its topic. The returned slice holds the
// photos of each group re-evaluation.
func (fixture *adviceFixture) groupWithANewPhoto(t *testing.T, account *photoAccount) *[][]domain.PromptPhoto {
	t.Helper()
	fixture.media(t, 501, 30, "photo")
	fixture.tick(t)
	advice := fixture.active(t)[0]
	turns := &[][]domain.PromptPhoto{}
	fixture.script.group = func(context.Context, string, bool) (string, error) {
		*turns = append(*turns, fixture.script.photos[len(fixture.script.photos)-1])
		return fmt.Sprintf(`{"assignments":[{"message_id":605,"advice_id":%d}],"suggestions":[]}`, advice.ID), nil
	}
	fixture.now = fixture.now.Add(5 * time.Minute)
	fixture.media(t, 605, 1, "photo")
	return turns
}

// Feature: 建議批次的照片
//
//	Scenario: 群組重新評估的新照片因帳號沒連上而延後（inbox-advice-images: Photos of an advice batch are downloaded within bounds）
//	  Given 已送出的建議，同話題新來一張照片時帳號沒有連線
//	  When tick，帳號連上後 10 分鐘再 tick
//	  Then 第一次沒有重新評估；第二次帶著新舊照片重新評估
func Test_AdviceRunner_Photos_ReevaluationWaitsForTheAccount(t *testing.T) {
	fixture := newAdviceFixture(t)
	account, _ := fixture.withPhotos(t)
	turns := fixture.groupWithANewPhoto(t, account)

	account.offline = true
	fixture.tick(t)
	offline := len(*turns)
	account.offline = false
	fixture.now = fixture.now.Add(10 * time.Minute)
	fixture.tick(t)

	if offline != 0 || len(*turns) != 1 {
		t.Fatalf("turns while offline %d, after %d", offline, len(*turns))
	}
	if loaded, missing := loadedIDs((*turns)[0]); !slices.Equal(loaded, []int64{501, 605}) || len(missing) != 0 {
		t.Fatalf("loaded %v, missing %v", loaded, missing)
	}
}

// Feature: 建議批次的照片
//
//	Scenario: 重新評估用完嘗試次數時不帶新照片進行（inbox-advice-images: Photos of an advice batch are downloaded within bounds）
//	  Given 同話題新照片一直下載不到，帳號沒有連線
//	  When 每 10 分鐘 tick 一次，共三次
//	  Then 第三次才重新評估，新照片列為未載入
func Test_AdviceRunner_Photos_ReevaluatesWithoutThemOnTheLastAttempt(t *testing.T) {
	fixture := newAdviceFixture(t)
	account, _ := fixture.withPhotos(t)
	turns := fixture.groupWithANewPhoto(t, account)
	account.offline = true

	var counts []int
	for range 3 {
		fixture.tick(t)
		counts = append(counts, len(*turns))
		fixture.now = fixture.now.Add(10 * time.Minute)
	}

	if !slices.Equal(counts, []int{0, 0, 1}) {
		t.Fatalf("turns after each tick = %v", counts)
	}
	if loaded, missing := loadedIDs((*turns)[0]); !slices.Equal(loaded, []int64{501}) || !slices.Equal(missing, []int64{605}) {
		t.Fatalf("loaded %v, missing %v", loaded, missing)
	}
}

// Feature: 收件匣背景任務
//
//	Scenario: 啟動後第一次建議等使用者帳號連上，最多 2 分鐘；之後斷線不擋（go-inbox-advice: Proactive advice parity）
//	  Given 帳號尚未連上的服務與一則請求
//	  When 依序在 0 秒、30 秒（仍未連上）、60 秒（已連上）各一步；另一個服務一直沒連上，在 0、1、2 分鐘各一步
//	  Then 前者到連上那步才分析；後者在 2 分鐘那步分析
func Test_Service_Step_FirstAdviceWaitsForTheAccount(t *testing.T) {
	for name, scenario := range map[string]struct {
		connectedFrom time.Duration
		steps         []time.Duration
		want          []int
	}{
		"connects":       {connectedFrom: time.Minute, steps: []time.Duration{0, 30 * time.Second, time.Minute}, want: []int{0, 0, 1}},
		"never connects": {connectedFrom: time.Hour, steps: []time.Duration{0, time.Minute, 2 * time.Minute}, want: []int{0, 0, 1}},
	} {
		t.Run(name, func(t *testing.T) {
			advice := newAdviceFixture(t)
			digest := newDigest(t)
			digest.settings.Result.Config = advice.config
			digest.now = advice.now
			advice.runner.Now = func() time.Time { return digest.now }
			started := digest.now
			service := &inbox.Service{Digest: digest.digest, Root: digest.root, State: digest.repository, Advice: advice.runner,
				UserConnected: func() bool { return digest.now.Sub(started) >= scenario.connectedFrom }}
			advice.capture(t, domain.In, 1, 30, "@alice 請確認報價")

			var got []int
			for _, offset := range scenario.steps {
				digest.now = started.Add(offset)
				service.Step(t.Context())
				analyzed, _, _ := advice.script.counts()
				got = append(got, analyzed)
			}

			if !slices.Equal(got, scenario.want) {
				t.Fatalf("analysis turns after each step = %v, want %v", got, scenario.want)
			}
		})
	}
}

// Feature: 收件匣背景任務
//
//	Scenario: 等帳號期間不等下一次輪詢，連上就跑建議（go-inbox-advice: Proactive advice parity）
//	  Given 輪詢間隔一小時的服務，帳號啟動後第三次詢問才算連上
//	  When Start
//	  Then 幾秒內就分析了請求
func Test_Service_Start_RunsTheAdviceSoonAfterTheAccountConnects(t *testing.T) {
	advice := newAdviceFixture(t)
	digest := newDigest(t)
	digest.settings.Result.Config = advice.config
	digest.now = advice.now
	advice.runner.Now = func() time.Time { return digest.now }
	analyzed := make(chan struct{}, 4)
	advice.script.analyze = func(context.Context, string, []domain.OpenSuggestion) (string, error) {
		analyzed <- struct{}{}
		return suggestJSON, nil
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"ok":true,"result":{"message_id":5}}`))
	}))
	t.Cleanup(server.Close)
	var asked atomic.Int32
	service := &inbox.Service{Digest: digest.digest, Root: digest.root, State: digest.repository, Advice: advice.runner, Poll: time.Hour,
		UserConnected: func() bool { return asked.Add(1) >= 3 }}
	advice.capture(t, domain.In, 1, 30, "@alice 請確認報價")

	stop := service.Start(t.Context(), advice.config, telegram.NewClient(server.URL, "123:token"))
	defer stop()

	select {
	case <-analyzed:
	case <-time.After(10 * time.Second):
		t.Fatal("the advice did not run after the account connected")
	}
}
