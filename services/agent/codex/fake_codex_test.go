package codex_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Environment variables that turn the test binary into a fake codex.
const (
	fakeScriptsEnv = "TELEBRAIN_TEST_CODEX"
	fakeCaptureEnv = "TELEBRAIN_TEST_CODEX_CAPTURE"
	fakePIDsEnv    = "TELEBRAIN_TEST_CODEX_PIDS"
	fakeSleepEnv   = "TELEBRAIN_TEST_CODEX_SLEEP"
)

// defaultScript is what a turn prints when no script file exists for it.
const defaultScript = `{"type":"thread.started","thread_id":"T1"}
{"type":"turn.completed"}
`

// capturedCall is what one fake codex process saw.
type capturedCall struct {
	Args []string
	// Stdin is everything the process read from standard input.
	Stdin string
	Cwd   string
	Token string
	Term  string
	// TokenEnv holds every environment variable whose name starts with TELEBRAIN_MCP_TOKEN.
	TokenEnv map[string]string
}

// runFakeCodex plays one codex turn: it records its command line, waits for stdin to close, and prints the script of
// the turn. Script lines starting with "#exit N", "#stderr TEXT", "#sleep" and "#child" act instead of printing.
func runFakeCodex(scriptsDir string) {
	input, _ := io.ReadAll(os.Stdin)
	turn := recordCall(string(input))
	script, err := os.ReadFile(filepath.Join(scriptsDir, strconv.Itoa(turn)+".jsonl"))
	if err != nil {
		script = []byte(defaultScript)
	}
	exitCode := 0
	scanner := bufio.NewScanner(strings.NewReader(string(script)))
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "#exit "):
			exitCode, _ = strconv.Atoi(strings.TrimPrefix(line, "#exit "))
		case strings.HasPrefix(line, "#stderr "):
			fmt.Fprintln(os.Stderr, strings.TrimPrefix(line, "#stderr "))
		case line == "#sleep":
			time.Sleep(time.Hour)
		case line == "#child":
			startSleepingChild()
		case strings.TrimSpace(line) != "":
			fmt.Fprintln(os.Stdout, line)
		}
	}
	os.Exit(exitCode)
}

// recordCall appends this process's command line to the capture file and returns the 1-based turn number.
func recordCall(input string) int {
	path := os.Getenv(fakeCaptureEnv)
	if path == "" {
		return 1
	}
	previous, _ := os.ReadFile(path)
	turn := strings.Count(string(previous), "\n") + 1
	workDir, _ := os.Getwd()
	tokenEnv := map[string]string{}
	for _, entry := range os.Environ() {
		if name, value, found := strings.Cut(entry, "="); found && strings.HasPrefix(name, "TELEBRAIN_MCP_TOKEN") {
			tokenEnv[name] = value
		}
	}
	entry, _ := json.Marshal(capturedCall{Args: os.Args[1:], Stdin: input, Cwd: workDir, Token: os.Getenv("TELEBRAIN_MCP_TOKEN"), Term: os.Getenv("TERM"), TokenEnv: tokenEnv})
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		fmt.Fprintln(file, string(entry))
		_ = file.Close()
	}
	return turn
}

// startSleepingChild starts a child process that only waits and writes "<codex pid> <child pid>" to the pid file.
func startSleepingChild() {
	child := exec.Command(os.Args[0])
	child.Env = append(os.Environ(), fakeSleepEnv+"=1", fakeScriptsEnv+"=")
	if err := child.Start(); err != nil {
		return
	}
	if path := os.Getenv(fakePIDsEnv); path != "" {
		_ = os.WriteFile(path, []byte(fmt.Sprintf("%d %d", os.Getpid(), child.Process.Pid)), 0o600)
	}
}
