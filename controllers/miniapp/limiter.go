package miniapp

import (
	"sync"
	"time"
)

// limiter counts the hits of each key in a fixed window.
type limiter struct {
	limit int

	mutex   sync.Mutex
	windows map[string]*window
}

type window struct {
	start time.Time
	count int
}

func newLimiter(limit int) *limiter {
	return &limiter{limit: limit, windows: map[string]*window{}}
}

// allow counts a hit of key and reports whether it is within the limit of the current window.
func (counter *limiter) allow(key string) bool {
	now := time.Now()
	counter.mutex.Lock()
	defer counter.mutex.Unlock()
	current, isKnown := counter.windows[key]
	if isKnown && now.Sub(current.start) < limitWindow {
		if current.count >= counter.limit {
			return false
		}
		current.count++
		return true
	}
	if !isKnown && len(counter.windows) >= trackedKeys {
		counter.dropOldest()
	}
	counter.windows[key] = &window{start: now, count: 1}
	return true
}

func (counter *limiter) dropOldest() {
	var oldestKey string
	var oldest time.Time
	isFirst := true
	for key, current := range counter.windows {
		if isFirst || current.start.Before(oldest) {
			oldestKey, oldest, isFirst = key, current.start, false
		}
	}
	delete(counter.windows, oldestKey)
}
