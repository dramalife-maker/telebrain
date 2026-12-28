package harness

import (
	"context"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"telebrain/contract-tests/internal/mcpclient"
)

const (
	startTimeout = 45 * time.Second
	stopTimeout  = 15 * time.Second

	// FakeBotToken is the Bot API token saved into every instance.
	FakeBotToken = "123456:CONTRACT"
	// MCPToken is the MCP bearer token saved into every instance.
	MCPToken = "contract-mcp-token"
	// DefaultChatID is the allowed chat and DefaultUserID the allowed user and admin.
	DefaultChatID = int64(1001)
	DefaultUserID = int64(1001)
)

var setupURLPattern = regexp.MustCompile(`http://127\.0\.0\.1:(\d+)/\?view=settings`)

// ProjectSpec is an enabled project seeded after the instance reaches running mode.
// An empty Path creates a temporary directory under the instance directory.
type ProjectSpec struct {
	Name         string
	Path         string
	Description  string
	Aliases      []string
	SystemPrompt string
	Writable     bool
}

// Options configures one instance.
type Options struct {
	// Bot and Agent default to fresh fakes.
	Bot   *FakeBot
	Agent *FakeAgent
	// ChatID and UserID default to DefaultChatID and DefaultUserID: the chat is
	// the only allowed chat; the user is its only allowed user and the admin.
	ChatID int64
	UserID int64
	// OtherUserIDs are further users the chat allows; they are not the admin.
	OtherUserIDs []int64
	// ExtraChatIDs are further allowed chats (admin = UserID); used when a test
	// needs more than one main-chat session in the same instance.
	ExtraChatIDs []int64
	// AgentNames lists enabled agent keys that all use one provider running the
	// FakeAgent. The first name is brain.agent. Empty means ["fake"].
	AgentNames []string
	// AgentProfile is the kind of that provider. Empty means "claude-code".
	AgentProfile string
	// Projects are enabled projects created after the instance is running.
	Projects []ProjectSpec
	// MutateConfig edits the config JSON before it is saved.
	MutateConfig func(config map[string]any)
	// InboxFeed when set is wired as TELEBRAIN_INBOX_TEST_FEED_URL (loopback).
	InboxFeed *FakeInboxFeed
	// DefaultInterestFeed leaves the default interest feed schedule to be created at the first start; without it the
	// instance records that it was created before the apply, so its schedule list starts empty.
	DefaultInterestFeed bool
	// SetupOnly leaves the instance in setup mode: Start returns once the setup
	// address is known and Console talks to it; nothing is saved or applied.
	SetupOnly bool
	// PathDirs, when not nil, replaces the PATH of the executable with these directories.
	PathDirs []string
	// ExtraEnv are further "NAME=value" entries of the executable's environment.
	ExtraEnv []string
}

// Instance is a running telebrain executable with its own directory, database,
// port and fakes.
type Instance struct {
	Dir      string
	DBPath   string
	Port     int
	BaseURL  string
	MCPToken string
	ChatID   int64
	UserID   int64

	Console *Console
	Bot     *FakeBot
	Agent   *FakeAgent
	Feed    *FakeInboxFeed

	binPath       string
	pathDirs      []string
	extraEnv      []string
	homeDirectory string
	botURL        string
	feedURL       string
	command       *exec.Cmd
	output        *lockedBuffer
	exited        chan struct{}
}

type lockedBuffer struct {
	mutex   sync.Mutex
	builder strings.Builder
}

func (buffer *lockedBuffer) Write(content []byte) (int, error) {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()
	return buffer.builder.Write(content)
}

func (buffer *lockedBuffer) String() string {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()
	return buffer.builder.String()
}

// Start launches the executable named by TELEBRAIN_BIN against an empty
// database, configures it through the settings API and waits until it serves
// in running mode and has greeted the home chat.
func Start(ctx context.Context, t *testing.T, opts Options) *Instance {
	t.Helper()

	// 1. 找出受測執行檔並確認它能指向假 Bot API
	binPath, err := ResolveBinPath(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckTelegramOverride(binPath); err != nil {
		t.Fatal(err)
	}

	// 2. 補預設值並準備暫存目錄與假服務
	if opts.ChatID == 0 {
		opts.ChatID = DefaultChatID
	}
	if opts.UserID == 0 {
		opts.UserID = DefaultUserID
	}
	if opts.Bot == nil {
		opts.Bot = NewFakeBot(t)
	}
	directory := t.TempDir()
	if opts.Agent == nil {
		opts.Agent = NewFakeAgent(t, directory)
	}
	homeDirectory := filepath.Join(directory, "home")
	if err := os.MkdirAll(homeDirectory, 0o755); err != nil {
		t.Fatalf("create home directory: %v", err)
	}
	port := reservePort(t)
	feedURL := ""
	if opts.InboxFeed != nil {
		feedURL = opts.InboxFeed.URL()
	}
	instance := &Instance{
		Dir:           directory,
		DBPath:        filepath.Join(directory, "telebrain.db"),
		Port:          port,
		BaseURL:       "http://127.0.0.1:" + strconv.Itoa(port),
		MCPToken:      MCPToken,
		ChatID:        opts.ChatID,
		UserID:        opts.UserID,
		Bot:           opts.Bot,
		Agent:         opts.Agent,
		Feed:          opts.InboxFeed,
		binPath:       binPath,
		pathDirs:      opts.PathDirs,
		extraEnv:      opts.ExtraEnv,
		homeDirectory: homeDirectory,
		botURL:        opts.Bot.URL(),
		feedURL:       feedURL,
		output:        &lockedBuffer{},
		exited:        make(chan struct{}),
	}

	// 3. 啟動行程；清理函式在 TempDir 之後註冊，先於目錄刪除執行
	instance.spawn(t)
	t.Cleanup(func() {
		instance.Stop()
		if t.Failed() {
			instance.dumpDiagnostics(t)
		}
	})

	// 4. 以設定 API 進入 running
	instance.configure(ctx, t, opts)
	return instance
}

// spawn starts the executable process for this instance.
func (instance *Instance) spawn(t *testing.T) {
	t.Helper()
	command := exec.Command(instance.binPath, "--console", instance.DBPath)
	command.Dir = instance.Dir
	command.Env = overrideEnv(buildIsolatedEnv(instance.homeDirectory, instance.botURL, instance.feedURL), instance.pathDirs, instance.extraEnv)
	command.Stdout = instance.output
	command.Stderr = instance.output
	if err := command.Start(); err != nil {
		t.Fatalf("start %s: %v", instance.binPath, err)
	}
	instance.command = command
	instance.exited = make(chan struct{})
	go func() {
		_ = command.Wait()
		close(instance.exited)
	}()
}

// Restart stops the executable and starts it again on the same database, bot and
// agent; waits until the configured port reports running mode.
func (instance *Instance) Restart(ctx context.Context, t *testing.T) {
	t.Helper()
	instance.Stop()
	instance.output = &lockedBuffer{}
	instance.spawn(t)
	Eventually(t, startTimeout, "mode running after restart on "+instance.BaseURL, func() bool {
		instance.failIfExited(t, "after restart")
		status, err := instance.Console.GetStatus(ctx)
		return err == nil && status["mode"] == "running"
	})
}

// Stop kills the executable and waits for it to exit.
func (instance *Instance) Stop() {
	if instance.command == nil || instance.command.Process == nil {
		return
	}
	_ = instance.command.Process.Kill()
	select {
	case <-instance.exited:
	case <-time.After(stopTimeout):
	}
}

// ReadOutput returns everything the executable has written to stdout and stderr.
func (instance *Instance) ReadOutput() string { return instance.output.String() }

// NewMCPClient returns an initialized client for the instance's MCP endpoint.
func (instance *Instance) NewMCPClient(ctx context.Context, t testing.TB) *mcpclient.Client {
	t.Helper()
	client := &mcpclient.Client{
		URL:     instance.BaseURL + "/mcp",
		Headers: map[string]string{"Authorization": "Bearer " + instance.MCPToken},
	}
	if err := client.Initialize(ctx); err != nil {
		t.Fatalf("mcp initialize: %v", err)
	}
	return client
}

// CallTool calls one MCP tool and returns its text; transport errors fail the test.
func (instance *Instance) CallTool(ctx context.Context, t testing.TB, client *mcpclient.Client, tool string, arguments map[string]any) string {
	t.Helper()
	result, err := client.CallTool(ctx, tool, arguments)
	if err != nil {
		t.Fatalf("mcp %s: %v", tool, err)
	}
	return result.Text
}

func (instance *Instance) dumpDiagnostics(t testing.TB) {
	t.Logf("telebrain output:\n%s", instance.ReadOutput())
	t.Logf("timeline of the fake services (user updates, bot calls, agent log):\n%s", instance.Timeline())
}

// configure 從 setup 模式用設定 API 完成設定並等到 running。
func (instance *Instance) configure(ctx context.Context, t *testing.T, opts Options) {
	t.Helper()

	// 1. 從輸出找出 setup 模式的位址
	var setupBase string
	Eventually(t, startTimeout, "setup-mode URL in the output", func() bool {
		instance.failIfExited(t, "before setup mode")
		if match := setupURLPattern.FindStringSubmatch(instance.ReadOutput()); match != nil {
			setupBase = "http://127.0.0.1:" + match[1]
			return true
		}
		return false
	})
	setupConsole := &Console{Base: setupBase}
	if opts.SetupOnly {
		instance.Console = setupConsole
		return
	}

	// 2. 讀範本設定、改成測試設定並儲存
	template := setupConsole.Expect(ctx, t, http.StatusOK, http.MethodGet, "/settings/api/config", nil).DecodeObject(t)
	config, isObject := template["config"].(map[string]any)
	if !isObject {
		t.Fatalf("GET /settings/api/config has no config object: %v", template)
	}
	instance.fillConfig(config, opts)
	if opts.MutateConfig != nil {
		opts.MutateConfig(config)
	}
	saved := setupConsole.Call(ctx, t, http.MethodPut, "/settings/api/config", config)
	if saved.Status != http.StatusOK {
		t.Fatalf("PUT /settings/api/config: HTTP %d: %s", saved.Status, saved.Body)
	}

	// 設定 API 不寫 user_client_configured（狀態旗標，由登入寫入）：要求它的測試實例直接寫資料庫
	if inbox, _ := config["inbox"].(map[string]any); inbox != nil && inbox["user_client_configured"] == true {
		instance.SetUserClientConfigured(t, true)
	}

	if !opts.DefaultInterestFeed {
		ExecSQL(t, instance, `INSERT INTO app_settings (key, value, updated_at) VALUES ('state.schedule_interest_feed_seeded', 'true', '2026-12-07 09:00:00+08:00')
			ON CONFLICT(key) DO UPDATE SET value = 'true';`)
	}

	// 3. 套用設定
	applied := setupConsole.Expect(ctx, t, http.StatusOK, http.MethodPost, "/settings/api/apply", nil).DecodeObject(t)
	if applied["ok"] != true {
		t.Fatalf("POST /settings/api/apply: %v", applied)
	}

	// 4. 等正式 port 回報 running，再等主場收到問候
	instance.Console = &Console{Base: instance.BaseURL}
	Eventually(t, startTimeout, "mode running on "+instance.BaseURL, func() bool {
		instance.failIfExited(t, "while starting")
		status, err := instance.Console.GetStatus(ctx)
		return err == nil && status["mode"] == "running"
	})
	instance.Bot.WaitDelivered(t, opts.ChatID, "", startTimeout)

	// 5. 寫入測試用專案（目錄必須存在）
	for _, project := range opts.Projects {
		path := project.Path
		if path == "" {
			path = filepath.Join(instance.Dir, "projects", project.Name)
			if err := os.MkdirAll(path, 0o755); err != nil {
				t.Fatalf("create project path %s: %v", path, err)
			}
		}
		instance.AddProject(ctx, t, ProjectSpec{
			Name: project.Name, Path: path, Description: project.Description,
			Aliases: project.Aliases, SystemPrompt: project.SystemPrompt, Writable: project.Writable,
		})
	}
}

// FillConfig applies to a template configuration what Start would save: the allowed chat of this instance, its MCP
// port and its fake agent.
func (instance *Instance) FillConfig(config map[string]any) {
	instance.fillConfig(config, Options{ChatID: instance.ChatID, UserID: instance.UserID, Agent: instance.Agent})
}

// fillConfig 把範本設定改成：允許的聊天與使用者、本實例的 MCP 與假 agent、全天送提醒（提醒時段留空；要時段的測試
// 在 MutateConfig 指定）。
func (instance *Instance) fillConfig(config map[string]any, opts Options) {
	allowed := map[string]any{
		strconv.FormatInt(opts.ChatID, 10): map[string]any{"user_ids": allowedUserIDs(opts), "require_mention": false},
	}
	for _, chatID := range opts.ExtraChatIDs {
		allowed[strconv.FormatInt(chatID, 10)] = map[string]any{
			"user_ids":        []any{opts.UserID},
			"require_mention": false,
		}
	}
	config["chat"] = map[string]any{
		"platform":       "telegram",
		"token":          FakeBotToken,
		"allowed":        allowed,
		"group_id":       opts.ChatID,
		"admin_id":       opts.UserID,
		"home_thread_id": nil,
	}
	config["mcp"] = map[string]any{"host": "127.0.0.1", "port": instance.Port, "token": instance.MCPToken}
	brain, isObject := config["brain"].(map[string]any)
	if !isObject {
		brain = map[string]any{}
	}
	agentNames := opts.AgentNames
	if len(agentNames) == 0 {
		agentNames = []string{"fake"}
	}
	profile := opts.AgentProfile
	if profile == "" {
		profile = "claude-code"
	}
	brain["agent"] = agentNames[0]
	config["brain"] = brain
	providerID := UseAgent(config, profile, opts.Agent)
	agents := map[string]any{}
	for _, name := range agentNames {
		agents[name] = map[string]any{"provider_id": providerID, "enabled": true}
	}
	config["agents"] = agents
	if heartbeat, isObject := config["heartbeat"].(map[string]any); isObject {
		heartbeat["active_hours"] = ""
	}
}

// allowedUserIDs lists the admin first, then the other allowed users.
func allowedUserIDs(opts Options) []any {
	userIDs := []any{opts.UserID}
	for _, userID := range opts.OtherUserIDs {
		userIDs = append(userIDs, userID)
	}
	return userIDs
}

func (instance *Instance) failIfExited(t *testing.T, phase string) {
	t.Helper()
	select {
	case <-instance.exited:
		t.Fatalf("executable exited %s:\n%s", phase, instance.ReadOutput())
	default:
	}
}

// Ports of the instances, both included: below the ranges Linux (32768 up) and Windows (49152 up) take the ports of
// ":0" listeners and outgoing connections from, so neither setup mode nor a connection gets the port of an instance.
const (
	instancePortMin = 20000
	instancePortMax = 29999
)

// instancePorts counts the ports tried; it starts at a random one, so test processes at the same time rarely meet.
var instancePorts atomic.Uint32

func init() { instancePorts.Store(rand.Uint32N(instancePortMax - instancePortMin + 1)) }

// reservePort returns a port for an instance that can be bound now and that no other instance of this process got.
func reservePort(t testing.TB) int {
	t.Helper()
	const count = instancePortMax - instancePortMin + 1
	for range count {
		port := instancePortMin + int(instancePorts.Add(1)%count)
		listener, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
		if err != nil {
			continue
		}
		_ = listener.Close()
		return port
	}
	t.Fatalf("no port from %d to %d can be bound", instancePortMin, instancePortMax)
	return 0
}

// buildIsolatedEnv keeps the parent environment minus anything that could
// redirect telebrain to real data or non-loopback proxies.
// overrideEnv replaces the PATH entries with pathDirs when it is not nil and appends extra.
func overrideEnv(environment, pathDirs, extra []string) []string {
	if pathDirs != nil {
		environment = slices.DeleteFunc(environment, func(entry string) bool {
			name, _, _ := strings.Cut(entry, "=")
			return strings.EqualFold(name, "PATH")
		})
		environment = append(environment, "PATH="+strings.Join(pathDirs, string(os.PathListSeparator)))
	}
	return append(environment, extra...)
}

func buildIsolatedEnv(homeDirectory, botURL, feedURL string) []string {
	dropped := map[string]bool{
		"HTTP_PROXY": true, "HTTPS_PROXY": true, "ALL_PROXY": true, "NO_PROXY": true,
		"APPDATA": true, "LOCALAPPDATA": true, "HOME": true, "XDG_CONFIG_HOME": true, "XDG_DATA_HOME": true,
		"USERPROFILE": true, "HOMEDRIVE": true, "HOMEPATH": true,
	}
	var environment []string
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		upperName := strings.ToUpper(name)
		if dropped[upperName] || strings.HasPrefix(upperName, "TELEBRAIN_") {
			continue
		}
		environment = append(environment, entry)
	}
	environment = append(environment,
		"APPDATA="+homeDirectory, "LOCALAPPDATA="+homeDirectory, "HOME="+homeDirectory,
		"XDG_CONFIG_HOME="+homeDirectory, "XDG_DATA_HOME="+homeDirectory,
		"USERPROFILE="+homeDirectory,
		"NO_PROXY=127.0.0.1,localhost",
		EnvTelegramAPI+"="+botURL,
		EnvTestTickTriggers+"=1",
	)
	if volume := filepath.VolumeName(homeDirectory); volume != "" {
		environment = append(environment, "HOMEDRIVE="+volume, "HOMEPATH="+homeDirectory[len(volume):])
	}
	if feedURL != "" {
		environment = append(environment, EnvInboxFeed+"="+feedURL)
	}
	return environment
}
