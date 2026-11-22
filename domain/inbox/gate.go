// Package inbox holds the rules of the inbox: which observed messages are captured and the shape of a captured record.
package inbox

// Active reports whether the inbox captures messages: the user client must be configured, and either its session can be
// reopened or the test feed stands in for it.
func Active(userClientConfigured, sessionValid, feedOverride bool) bool {
	return userClientConfigured && (sessionValid || feedOverride)
}
