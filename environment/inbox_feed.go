package environment

import (
	"fmt"
	"net/url"
	"strings"
)

// EnvInboxTestFeedURL replaces the MTProto inbox receive with a long-polled feed when set.
const EnvInboxTestFeedURL = "TELEBRAIN_INBOX_TEST_FEED_URL"

// ResolveInboxTestFeedURL returns the feed base URL, or nil when the variable is unset or blank. A value that is not an
// http(s) URL with a host is an error naming the variable.
func ResolveInboxTestFeedURL(getEnv func(string) string) (*url.URL, error) {
	value := strings.TrimSpace(getEnv(EnvInboxTestFeedURL))
	if value == "" {
		return nil, nil
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return nil, fmt.Errorf("%s 不是合法網址（%w）", EnvInboxTestFeedURL, err)
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("%s 必須是 http 或 https 網址", EnvInboxTestFeedURL)
	}
	return parsed, nil
}
