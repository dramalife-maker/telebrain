package agent_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	domain "telebrain/domain/modelcatalog"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/agent"
)

// modelCLIEnv turns the test binary into a model listing CLI: "print" writes the text of modelOutputEnv, "exit-three" writes
// the secret to standard error and exits with an error, "hang" never answers, "flood" writes more than the lister reads.
// Every run writes its arguments and the variable of the provider to the file modelReportEnv names.
const (
	modelCLIEnv    = "TELEBRAIN_TEST_MODEL_CLI"
	modelOutputEnv = "TELEBRAIN_TEST_MODEL_OUTPUT"
	modelReportEnv = "TELEBRAIN_TEST_MODEL_REPORT"
	modelSecretEnv = "TELEBRAIN_TEST_MODEL_SECRET"
)

type modelRun struct {
	Args   []string
	Secret string
}

func runModelCLI(mode string) {
	if path := os.Getenv(modelReportEnv); path != "" {
		encoded, _ := json.Marshal(modelRun{Args: os.Args[1:], Secret: os.Getenv(modelSecretEnv)})
		_ = os.WriteFile(path, encoded, 0o600)
	}
	switch mode {
	case "print":
		fmt.Print(os.Getenv(modelOutputEnv))
	case "exit-three":
		fmt.Fprintf(os.Stderr, "login failed for key %s\n", os.Getenv(modelSecretEnv))
		os.Exit(3)
	case "hang":
		time.Sleep(time.Minute)
	case "flood":
		chunk := strings.Repeat("x", 1<<20)
		for range 10 {
			fmt.Print(chunk)
		}
	}
	os.Exit(0)
}

// modelProvider is a provider of kind that starts the test binary as a model listing CLI.
func modelProvider(kind settingsdomain.ProfileName, mode string, extra settingsdomain.EnvVars) settingsdomain.ProviderConfig {
	env := settingsdomain.EnvVars{modelCLIEnv: mode}
	maps.Copy(env, extra)
	return settingsdomain.ProviderConfig{ID: 1, Kind: kind, Name: "listing", Command: os.Args[0], Args: []string{"--start-the-agent"}, Env: env}
}

func newLister(provider settingsdomain.ProviderConfig, timeout time.Duration) *agent.ModelLister {
	return agent.NewModelLister(agent.ModelListerOptions{Providers: providerList{providers: []settingsdomain.ProviderConfig{provider}}, Timeout: timeout})
}

func readModelRun(t *testing.T, path string) modelRun {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the listing CLI did not start: %v", err)
	}
	var run modelRun
	if err := json.Unmarshal(content, &run); err != nil {
		t.Fatal(err)
	}
	return run
}

// reasonOf is the reason of a *RefreshFailure, or "" for any other error.
func reasonOf(err error) string {
	if failure, isFailure := errors.AsType[*domain.RefreshFailure](err); isFailure {
		return failure.Reason
	}
	return ""
}

// Feature: CLI 模型清單
//
//	Scenario: 用該 profile 預設 Provider 的指令與環境變數，只帶清單指令的參數（不帶 Provider 啟動 agent 的參數），輸出解析成模型（profile-model-catalog: CLI-backed profiles refresh their model lists from the CLI）
//	  Given codex、cursor、agy 各一個指向假 CLI 的 Provider（帶啟動 agent 的參數與一個環境變數），CLI 依各自格式列出模型
//	  When 讀三個 profile 的模型
//	  Then 假 CLI 收到 debug models、--list-models、models，沒有 Provider 的參數，有 Provider 的環境變數；回傳解析出的模型
//
// spectra-scenario: profile-model-catalog / Codex refresh succeeds
func Test_ModelLister_RunsTheListingCommandOfTheDefaultProvider(t *testing.T) {
	cases := []struct {
		kind   settingsdomain.ProfileName
		output string
		args   []string
		want   []domain.CLIModel
	}{
		{settingsdomain.ProfileCodex, `{"models":[{"slug":"gpt-a","display_name":"GPT A","visibility":"list"},{"slug":"gpt-b","display_name":"GPT B","visibility":"list"}]}`, []string{"debug", "models"},
			[]domain.CLIModel{{ID: "gpt-a", Label: "GPT A"}, {ID: "gpt-b", Label: "GPT B"}}},
		{settingsdomain.ProfileCursor, "Available models\n\nauto - Auto (current, default)\ngpt-5.2 - GPT-5.2\n", []string{"--list-models"},
			[]domain.CLIModel{{ID: "auto", Label: "Auto"}, {ID: "gpt-5.2", Label: "GPT-5.2"}}},
		{settingsdomain.ProfileAgy, "Fetching available models...\ngemini-high\tGemini (High)\n", []string{"models"},
			[]domain.CLIModel{{ID: "gemini-high", Label: "Gemini (High)"}}},
	}
	for _, testCase := range cases {
		t.Run(string(testCase.kind), func(t *testing.T) {
			report := filepath.Join(t.TempDir(), "report.json")
			provider := modelProvider(testCase.kind, "print", settingsdomain.EnvVars{modelOutputEnv: testCase.output, modelReportEnv: report, modelSecretEnv: "from-provider"})

			got, err := newLister(provider, 0).ReadModels(t.Context(), string(testCase.kind))

			run := readModelRun(t, report)
			if err != nil || !slices.Equal(got, testCase.want) {
				t.Fatalf("models %+v, err %v", got, err)
			}
			if !slices.Equal(run.Args, testCase.args) || run.Secret != "from-provider" {
				t.Fatalf("the CLI ran with %+v", run)
			}
		})
	}
}

// Feature: CLI 模型清單
//
//	Scenario: 指令不在 PATH 上、Provider 讀不到、不是 CLI profile 都回白話原因
//	  Given 找不到指令的 lister、讀取 Provider 失敗的 lister
//	  When 讀 cursor 的模型、讀 codex 的模型、讀 claude-code 的模型
//	  Then 原因分別是「找不到指令 agent（尚未安裝，或不在 PATH 上）」「讀不到 AI Provider 設定」「這個 profile 沒有可從 CLI 讀取的模型清單」，都是 RefreshFailure
func Test_ModelLister_ExplainsWhyItCannotRead(t *testing.T) {
	missing := agent.NewModelLister(agent.ModelListerOptions{LookPath: onPath()})
	unreadable := agent.NewModelLister(agent.ModelListerOptions{Providers: providerList{err: errors.New("disk")}})

	_, notInstalled := missing.ReadModels(t.Context(), "cursor")
	_, noProviders := unreadable.ReadModels(t.Context(), "codex")
	_, notListed := missing.ReadModels(t.Context(), "claude-code")

	for _, testCase := range []struct {
		err  error
		want string
	}{
		{notInstalled, "找不到指令 agent（尚未安裝，或不在 PATH 上）"},
		{noProviders, "讀不到 AI Provider 設定"},
		{notListed, "這個 profile 沒有可從 CLI 讀取的模型清單"},
	} {
		if got := reasonOf(testCase.err); got != testCase.want {
			t.Errorf("reason %q, want %q (%v)", got, testCase.want, testCase.err)
		}
	}
}

// Feature: CLI 模型清單
//
//	Scenario: CLI 結束時回報錯誤：原因帶結束狀態與 stderr 的尾端，但環境變數的值被遮蔽，也不含完整指令列（profile-model-catalog: CLI-backed profiles refresh their model lists from the CLI）
//	  Given 結束碼 3 並把 Provider 環境變數的值寫進 stderr 的假 CLI
//	  When 讀 codex 的模型
//	  Then 回 RefreshFailure；原因含「結束時回報錯誤」與 stderr 的文字、有 ***、沒有那個值、沒有參數 debug
//
// spectra-scenario: profile-model-catalog / Refresh failure keeps the cache
func Test_ModelLister_FailureReasonHidesTheEnvironment(t *testing.T) {
	const secret = "sk-very-secret-value"
	provider := modelProvider(settingsdomain.ProfileCodex, "exit-three", settingsdomain.EnvVars{modelSecretEnv: secret})

	got, err := newLister(provider, 0).ReadModels(t.Context(), "codex")

	reason := reasonOf(err)
	if got != nil || !strings.Contains(reason, "結束時回報錯誤") || !strings.Contains(reason, "login failed for key ***") || strings.Contains(reason, secret) || strings.Contains(reason, "debug") {
		t.Fatalf("models %v, reason %q", got, reason)
	}
}

// Feature: CLI 模型清單
//
//	Scenario: CLI 逾時就結束整個行程樹並回說明逾時的原因
//	  Given 永遠不回答的假 CLI，逾時 300 毫秒
//	  When 讀 agy 的模型
//	  Then 在遠小於 CLI 睡眠的時間內回 RefreshFailure，原因說明該指令沒有回應
func Test_ModelLister_TimesOut(t *testing.T) {
	provider := modelProvider(settingsdomain.ProfileAgy, "hang", nil)
	started := time.Now()

	_, err := newLister(provider, 300*time.Millisecond).ReadModels(t.Context(), "agy")

	if reason := reasonOf(err); !strings.Contains(reason, "沒有回應") || time.Since(started) > 20*time.Second {
		t.Fatalf("reason %q after %v", reason, time.Since(started))
	}
}

// Feature: CLI 模型清單
//
//	Scenario: 輸出無法解讀或過長都是失敗，不留半套資料
//	  Given 輸出不是 JSON 的 codex 假 CLI；輸出超過 8 MiB 的 cursor 假 CLI
//	  When 讀兩者的模型
//	  Then 原因分別是「輸出無法解讀為模型清單」與「輸出過長」
func Test_ModelLister_UnreadableAndOversizedOutput(t *testing.T) {
	garbled := modelProvider(settingsdomain.ProfileCodex, "print", settingsdomain.EnvVars{modelOutputEnv: "oops, not json"})
	flood := modelProvider(settingsdomain.ProfileCursor, "flood", nil)

	_, garbledErr := newLister(garbled, 0).ReadModels(t.Context(), "codex")
	_, floodErr := newLister(flood, 0).ReadModels(t.Context(), "cursor")

	if reason := reasonOf(garbledErr); !strings.HasSuffix(reason, "的輸出無法解讀為模型清單") {
		t.Errorf("garbled reason %q", reason)
	}
	if reason := reasonOf(floodErr); !strings.HasSuffix(reason, "的輸出過長") {
		t.Errorf("flood reason %q", reason)
	}
}
