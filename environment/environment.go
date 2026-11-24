// Package environment holds startup options and values read from the process environment.
package environment

import (
	"fmt"
	"net/url"
	"strings"
)

// EnvTelegramAPIURL replaces the Telegram Bot API base URL when set.
const EnvTelegramAPIURL = "TELEBRAIN_TELEGRAM_API_URL"

const officialTelegramAPI = "https://api.telegram.org"

var compileVersion = "dev"

// SetCompileVersion records the version injected at build time; an empty value keeps the default.
func SetCompileVersion(version string) {
	if version != "" {
		compileVersion = version
	}
}

// Version returns the build version reported by GET /api/status.
func Version() string { return compileVersion }

var changelog string

// SetChangelog records the text of the CHANGELOG file embedded at build time.
func SetChangelog(text string) { changelog = text }

// Changelog returns the CHANGELOG text embedded at build time; empty when none was recorded.
func Changelog() string { return changelog }

// Options are the startup options from the command line.
type Options struct {
	// DBPath is the SQLite file the process uses.
	DBPath string
}

// ResolveTelegramAPIBase returns the Bot API base URL: the official API when
// the variable is unset or empty, otherwise the given http(s) URL without a
// trailing slash.
func ResolveTelegramAPIBase(getEnv func(string) string) (string, error) {
	value := strings.TrimSpace(getEnv(EnvTelegramAPIURL))
	if value == "" {
		return officialTelegramAPI, nil
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return "", fmt.Errorf("%s 不是合法網址（%w）", EnvTelegramAPIURL, err)
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", fmt.Errorf("%s 必須是 http 或 https 網址：%q", EnvTelegramAPIURL, value)
	}
	return strings.TrimRight(value, "/"), nil
}
