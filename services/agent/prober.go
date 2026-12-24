package agent

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"slices"
	"time"

	domain "telebrain/domain/agent"
	settingsdomain "telebrain/domain/settings"
)

// DefaultHandshakeTimeout bounds one handshake with an agent CLI.
const DefaultHandshakeTimeout = 20 * time.Second

// handshaker is a backend that can complete the initialization of its CLI without opening a session.
type handshaker interface {
	// Handshake runs in directory and returns once the CLI has initialized and its process tree has ended.
	Handshake(ctx context.Context, directory string) error
}

// ProberOptions configures a Prober; the zero value is the production setup.
type ProberOptions struct {
	// LookPath finds a command; nil is exec.LookPath.
	LookPath func(command string) (string, error)
	// Timeout bounds one handshake; zero is DefaultHandshakeTimeout.
	Timeout time.Duration
	// Providers reads the stored providers; nil probes the default providers.
	Providers settingsdomain.ProviderSource
	// Home is the home folder the account of a blank account folder is read in; nil is os.UserHomeDir.
	Home func() (string, error)
}

// Prober tells which brain CLIs are installed and whether they initialize.
type Prober struct {
	registry  map[settingsdomain.ProfileName]backendFactory
	lookPath  func(string) (string, error)
	timeout   time.Duration
	providers settingsdomain.ProviderSource
	home      func() (string, error)
}

var _ settingsdomain.BrainProbe = (*Prober)(nil)

// NewProber creates a prober over the profiles the resolver supports.
func NewProber(options ProberOptions) *Prober {
	if options.LookPath == nil {
		options.LookPath = exec.LookPath
	}
	if options.Timeout <= 0 {
		options.Timeout = DefaultHandshakeTimeout
	}
	if options.Home == nil {
		options.Home = os.UserHomeDir
	}
	return &Prober{registry: newRegistry(), lookPath: options.LookPath, timeout: options.Timeout, providers: options.Providers, home: options.Home}
}

// stored returns the configuration holding the providers to probe.
func (prober *Prober) stored(ctx context.Context) (settingsdomain.Config, error) {
	if prober.providers == nil {
		return settingsdomain.Config{Providers: settingsdomain.DefaultProviders()}, nil
	}
	providers, err := prober.providers.Providers(ctx)
	if err != nil {
		return settingsdomain.Config{}, err
	}
	return settingsdomain.Config{Providers: providers}, nil
}

// launchOf is the process of the default provider of profile; a profile without a provider starts its defaults.
func launchOf(config settingsdomain.Config, profile settingsdomain.ProfileName) settingsdomain.Launch {
	provider, found := config.DefaultProvider(profile)
	if !found {
		provider = settingsdomain.ProviderConfig{Kind: profile}
	}
	return provider.Launch()
}

// Detect implements settings.BrainProbe.
func (prober *Prober) Detect(ctx context.Context) []settingsdomain.BrainProfile {
	config, err := prober.stored(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not read the providers, detecting the default commands", "error", err)
	}
	profiles := settingsdomain.BrainProfiles()
	detected := make([]settingsdomain.BrainProfile, 0, len(profiles))
	for _, profile := range profiles {
		launch := launchOf(config, profile)
		_, lookErr := prober.lookPath(launch.Command)
		backend := prober.registry[profile](launch)
		detected = append(detected, settingsdomain.BrainProfile{
			Profile: profile, Command: launch.Command, Installed: lookErr == nil,
			SupportsInbox: domain.RequireAnalysis(string(profile), domain.Resolved{Backend: backend}) == nil,
		})
	}
	return detected
}

// Handshake implements settings.BrainProbe; the CLI runs in an empty temporary directory.
func (prober *Prober) Handshake(ctx context.Context, profile settingsdomain.ProfileName) error {
	factory, isRegistered := prober.registry[profile]
	if !isRegistered || !slices.Contains(settingsdomain.BrainProfiles(), profile) {
		return fmt.Errorf("%w: %q", settingsdomain.ErrUnknownBrainProfile, profile)
	}
	config, err := prober.stored(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not read the providers for a handshake", "error", err)
		return errors.New("讀不到 AI Provider 設定")
	}
	launch := launchOf(config, profile)
	if _, err := prober.lookPath(launch.Command); err != nil {
		return fmt.Errorf("找不到指令 %s（尚未安裝，或不在 PATH 上）", launch.Command)
	}
	backend, canShake := factory(launch).(handshaker)
	if !canShake {
		return fmt.Errorf("agent profile %q 不支援握手", profile)
	}
	directory, err := os.MkdirTemp("", "telebrain-handshake-")
	if err != nil {
		return fmt.Errorf("建立握手用的暫存資料夾：%w", err)
	}
	defer func() { _ = os.RemoveAll(directory) }()

	limited, cancel := context.WithTimeout(ctx, prober.timeout)
	defer cancel()
	err = backend.Handshake(limited, directory)
	if err != nil && errors.Is(limited.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		return fmt.Errorf("握手逾時：%s 在 %d 秒內沒有回應", launch.Command, max(1, int(prober.timeout.Seconds())))
	}
	if err != nil {
		return fmt.Errorf("握手失敗：%w", err)
	}
	return nil
}
