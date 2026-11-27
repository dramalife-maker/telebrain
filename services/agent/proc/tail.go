package proc

import (
	"fmt"
	"strings"
	"sync"
)

// tailBytes is how much of the end of a stream a Tail keeps.
const tailBytes = 600

// Tail is a writer that keeps the end of what a process wrote; it is safe for concurrent use.
type Tail struct {
	mutex   sync.Mutex
	content []byte
}

// Write implements io.Writer.
func (tail *Tail) Write(data []byte) (int, error) {
	tail.mutex.Lock()
	defer tail.mutex.Unlock()
	tail.content = append(tail.content, data...)
	if excess := len(tail.content) - tailBytes; excess > 0 {
		tail.content = append([]byte(nil), tail.content[excess:]...)
	}
	return len(data), nil
}

// String is the kept text with runs of white space collapsed to one space; a character cut at the start is dropped.
func (tail *Tail) String() string {
	tail.mutex.Lock()
	defer tail.mutex.Unlock()
	return strings.Join(strings.Fields(strings.ToValidUTF8(string(tail.content), "")), " ")
}

// Annotate appends the kept text to err; err is returned as it is when nothing was written.
func (tail *Tail) Annotate(err error) error {
	if text := tail.String(); text != "" {
		return fmt.Errorf("%w（%s）", err, text)
	}
	return err
}
