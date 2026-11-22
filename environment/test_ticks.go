package environment

import "strings"

// EnvTestTickTriggers registers the routes that run one background tick on demand when it is 1.
const EnvTestTickTriggers = "TELEBRAIN_TEST_TICK_TRIGGERS"

// ResolveTestTickTriggers reports whether the tick trigger routes are enabled: only the value 1 enables them.
func ResolveTestTickTriggers(getEnv func(string) string) bool {
	return strings.TrimSpace(getEnv(EnvTestTickTriggers)) == "1"
}
