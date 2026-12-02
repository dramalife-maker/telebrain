package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"time"

	domain "telebrain/domain/modelcatalog"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/agent/proc"
)

const (
	// DefaultModelListTimeout bounds one read of the model list of a CLI.
	DefaultModelListTimeout = 30 * time.Second
	// maxModelListBytes is the most of the standard output of a listing that is read.
	maxModelListBytes = 8 << 20
	// modelListWaitDelay bounds how long the exit of an ended CLI may be held back by a process that kept its streams.
	modelListWaitDelay = 2 * time.Second
	// maxReasonStderr is the most of the standard error of a failed listing that the reason carries.
	maxReasonStderr = 200
)

// modelListing is how one profile lists its models: the arguments after the command, and the reader of the output.
type modelListing struct {
	args  []string
	parse func(stdout string) ([]domain.CLIModel, error)
}

// modelListings are the profiles whose models come from their CLI. The command and the environment come from the
// default provider of the profile; its own arguments (they start the agent) are not used.
var modelListings = map[settingsdomain.ProfileName]modelListing{
	settingsdomain.ProfileCodex:  {args: []string{"debug", "models"}, parse: parseCodexModels},
	settingsdomain.ProfileCursor: {args: []string{"--list-models"}, parse: parseCursorModels},
	settingsdomain.ProfileAgy:    {args: []string{"models"}, parse: parseAgyModels},
}

// ModelListerOptions configures a ModelLister; the zero value is the production setup.
type ModelListerOptions struct {
	// LookPath finds a command; nil is exec.LookPath.
	LookPath func(command string) (string, error)
	// Timeout bounds one read; zero is DefaultModelListTimeout.
	Timeout time.Duration
	// Providers reads the stored providers; nil uses the default providers.
	Providers settingsdomain.ProviderSource
}

// ModelLister reads the model lists of the agent CLIs.
type ModelLister struct {
	lookPath  func(string) (string, error)
	timeout   time.Duration
	providers settingsdomain.ProviderSource
}

var _ domain.CLIReader = (*ModelLister)(nil)

// NewModelLister creates a lister.
func NewModelLister(options ModelListerOptions) *ModelLister {
	if options.LookPath == nil {
		options.LookPath = exec.LookPath
	}
	if options.Timeout <= 0 {
		options.Timeout = DefaultModelListTimeout
	}
	return &ModelLister{lookPath: options.LookPath, timeout: options.Timeout, providers: options.Providers}
}

// ReadModels implements modelcatalog.CLIReader: it runs the listing command of the profile with the command and the
// environment of its default provider, in an empty temporary directory, and ends the whole process tree when it ends or
// the timeout is over. Every failure is a *modelcatalog.RefreshFailure whose reason carries no environment value.
func (lister *ModelLister) ReadModels(ctx context.Context, profile string) ([]domain.CLIModel, error) {
	listing, isListed := modelListings[settingsdomain.ProfileName(profile)]
	if !isListed {
		return nil, &domain.RefreshFailure{Reason: "這個 profile 沒有可從 CLI 讀取的模型清單"}
	}
	config := settingsdomain.Config{Providers: settingsdomain.DefaultProviders()}
	if lister.providers != nil {
		providers, err := lister.providers.Providers(ctx)
		if err != nil {
			slog.WarnContext(ctx, "could not read the providers for a model list", "profile", profile, "error", err)
			return nil, &domain.RefreshFailure{Reason: "讀不到 AI Provider 設定"}
		}
		config = settingsdomain.Config{Providers: providers}
	}
	launch := launchOf(config, settingsdomain.ProfileName(profile))
	if _, err := lister.lookPath(launch.Command); err != nil {
		return nil, &domain.RefreshFailure{Reason: fmt.Sprintf("找不到指令 %s（尚未安裝，或不在 PATH 上）", launch.Command)}
	}
	stdout, err := lister.run(ctx, launch, listing.args)
	if err != nil {
		return nil, err
	}
	models, err := listing.parse(stdout)
	if err != nil {
		slog.WarnContext(ctx, "could not read a model list", "profile", profile, "error", err)
		return nil, &domain.RefreshFailure{Reason: fmt.Sprintf("%s 的輸出無法解讀為模型清單", launch.Command)}
	}
	return models, nil
}

// run starts the command and returns its standard output.
func (lister *ModelLister) run(ctx context.Context, launch settingsdomain.Launch, args []string) (string, error) {
	directory, err := os.MkdirTemp("", "telebrain-models-")
	if err != nil {
		return "", &domain.RefreshFailure{Reason: "建立暫存資料夾失敗"}
	}
	defer func() { _ = os.RemoveAll(directory) }()
	command, err := proc.Command(directory, launch.Command, args...)
	if err != nil {
		return "", &domain.RefreshFailure{Reason: err.Error()}
	}
	command.Env = append(os.Environ(), launch.Env...)
	command.WaitDelay = modelListWaitDelay
	proc.Configure(command)
	output := &cappedBuffer{limit: maxModelListBytes}
	diagnostics := &proc.Tail{}
	command.Stdout, command.Stderr = output, diagnostics

	limited, cancel := context.WithTimeout(ctx, lister.timeout)
	defer cancel()
	if err := command.Start(); err != nil {
		return "", &domain.RefreshFailure{Reason: fmt.Sprintf("無法啟動 %s", launch.Command)}
	}
	proc.Started(command)
	exited := make(chan error, 1)
	go func() { exited <- command.Wait() }()
	select {
	case err := <-exited:
		proc.TerminateTree(command)
		return lister.finish(launch, output, diagnostics, err)
	case <-limited.Done():
		proc.TerminateTree(command)
		<-exited
		if errors.Is(limited.Err(), context.DeadlineExceeded) {
			return "", &domain.RefreshFailure{Reason: fmt.Sprintf("%s 在 %d 秒內沒有回應", launch.Command, max(1, int(lister.timeout.Seconds())))}
		}
		return "", limited.Err()
	}
}

// finish turns the end of the process into its output or a failure.
func (lister *ModelLister) finish(launch settingsdomain.Launch, output *cappedBuffer, diagnostics *proc.Tail, err error) (string, error) {
	if output.isOver {
		return "", &domain.RefreshFailure{Reason: fmt.Sprintf("%s 的輸出過長", launch.Command)}
	}
	if err != nil {
		reason := fmt.Sprintf("%s 結束時回報錯誤（%v）", launch.Command, err)
		if text := redact(diagnostics.String(), launch.Env); text != "" {
			reason += "：" + takeText(text, maxReasonStderr)
		}
		return "", &domain.RefreshFailure{Reason: reason}
	}
	return output.String(), nil
}

// redact replaces every value of the "name=value" entries in text.
func redact(text string, env []string) string {
	for _, entry := range env {
		if _, value, found := strings.Cut(entry, "="); found && value != "" {
			text = strings.ReplaceAll(text, value, "***")
		}
	}
	return text
}

// takeText is the first limit runes of text.
func takeText(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}

// cappedBuffer keeps what is written up to limit bytes; isOver says more was written.
type cappedBuffer struct {
	limit  int
	isOver bool
	buffer bytes.Buffer
}

// Write implements io.Writer; it never fails, so the process is not blocked on a full pipe.
func (capped *cappedBuffer) Write(data []byte) (int, error) {
	if room := capped.limit - capped.buffer.Len(); len(data) > room {
		capped.isOver = true
		data = data[:max(room, 0)]
	}
	capped.buffer.Write(data)
	return len(data), nil
}

// String is what was kept.
func (capped *cappedBuffer) String() string { return capped.buffer.String() }
