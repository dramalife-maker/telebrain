package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"
)

const (
	jsonRPCVersion          = "2.0"
	errorCodeMethodNotFound = -32601
	maxMessageBytes         = 16 * 1024 * 1024
)

// errConnectionClosed is returned by calls made after the agent's output ended.
var errConnectionClosed = errors.New("agent 背景連線已經關閉")

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Error implements error.
func (err *rpcError) Error() string {
	return fmt.Sprintf("agent 回報錯誤 %d：%s", err.Code, err.Message)
}

// requestHandler answers a request the agent sent to the client; a nil error with a nil result answers null.
type requestHandler func(ctx context.Context, method string, params json.RawMessage) (any, *rpcError)

// notificationHandler receives the notifications of the agent.
type notificationHandler func(method string, params json.RawMessage)

// connection is a newline-delimited JSON-RPC 2.0 peer over the stdio of an agent process.
type connection struct {
	writer io.Writer

	writeMutex sync.Mutex

	mutex    sync.Mutex
	nextID   int64
	pending  map[int64]chan rpcMessage
	isClosed bool

	lastActivity time.Time
	activityLock sync.Mutex

	onRequest      requestHandler
	onNotification notificationHandler
	done           chan struct{}
}

func newConnection(reader io.Reader, writer io.Writer, onRequest requestHandler, onNotification notificationHandler) *connection {
	conn := &connection{
		writer:         writer,
		pending:        map[int64]chan rpcMessage{},
		lastActivity:   time.Now(),
		onRequest:      onRequest,
		onNotification: onNotification,
		done:           make(chan struct{}),
	}
	go conn.readLoop(reader)
	return conn
}

// touch records agent activity; Prompt's idle timeout counts from the last one.
func (conn *connection) touch() {
	conn.activityLock.Lock()
	conn.lastActivity = time.Now()
	conn.activityLock.Unlock()
}

// idleFor is the time since the last activity.
func (conn *connection) idleFor() time.Duration {
	conn.activityLock.Lock()
	defer conn.activityLock.Unlock()
	return time.Since(conn.lastActivity)
}

func (conn *connection) readLoop(reader io.Reader) {
	defer close(conn.done)
	defer conn.failPending()
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), maxMessageBytes)
	for scanner.Scan() {
		var message rpcMessage
		if err := json.Unmarshal(scanner.Bytes(), &message); err != nil {
			slog.Debug("agent wrote a line that is not JSON-RPC", "error", err)
			continue
		}
		conn.dispatch(message)
	}
}

func (conn *connection) dispatch(message rpcMessage) {
	switch {
	case message.Method != "" && len(message.ID) > 0:
		go conn.answerRequest(message)
	case message.Method != "":
		conn.touch()
		conn.onNotification(message.Method, message.Params)
	case len(message.ID) > 0:
		var id int64
		if err := json.Unmarshal(message.ID, &id); err != nil {
			return
		}
		conn.mutex.Lock()
		reply, isPending := conn.pending[id]
		delete(conn.pending, id)
		conn.mutex.Unlock()
		if isPending {
			reply <- message
		}
	}
}

func (conn *connection) answerRequest(request rpcMessage) {
	conn.touch()
	result, failure := conn.onRequest(context.Background(), request.Method, request.Params)
	response := rpcMessage{JSONRPC: jsonRPCVersion, ID: request.ID}
	if failure != nil {
		response.Error = failure
	} else {
		encoded, err := json.Marshal(result)
		if err != nil {
			response.Error = &rpcError{Code: -32603, Message: err.Error()}
		} else {
			response.Result = encoded
		}
	}
	if err := conn.write(response); err != nil {
		slog.Debug("could not answer an agent request", "method", request.Method, "error", err)
	}
}

func (conn *connection) failPending() {
	conn.mutex.Lock()
	defer conn.mutex.Unlock()
	conn.isClosed = true
	for id, reply := range conn.pending {
		close(reply)
		delete(conn.pending, id)
	}
}

func (conn *connection) write(message rpcMessage) error {
	message.JSONRPC = jsonRPCVersion
	encoded, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("encode %s: %w", message.Method, err)
	}
	conn.writeMutex.Lock()
	defer conn.writeMutex.Unlock()
	if _, err := conn.writer.Write(append(encoded, '\n')); err != nil {
		return fmt.Errorf("write %s: %w", message.Method, err)
	}
	return nil
}

// call sends a request and decodes its result into result (when not nil); it returns when the reply
// arrives, ctx ends or the connection closes.
func (conn *connection) call(ctx context.Context, method string, params, result any) error {
	encodedParams, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("encode %s params: %w", method, err)
	}
	reply := make(chan rpcMessage, 1)
	conn.mutex.Lock()
	if conn.isClosed {
		conn.mutex.Unlock()
		return errConnectionClosed
	}
	conn.nextID++
	id := conn.nextID
	conn.pending[id] = reply
	conn.mutex.Unlock()

	rawID := json.RawMessage(fmt.Sprint(id))
	if err := conn.write(rpcMessage{ID: rawID, Method: method, Params: encodedParams}); err != nil {
		conn.forget(id)
		return err
	}
	select {
	case message, isOpen := <-reply:
		if !isOpen {
			return errConnectionClosed
		}
		if message.Error != nil {
			return message.Error
		}
		if result != nil && len(message.Result) > 0 {
			if err := json.Unmarshal(message.Result, result); err != nil {
				return fmt.Errorf("decode %s result: %w", method, err)
			}
		}
		return nil
	case <-ctx.Done():
		conn.forget(id)
		return fmt.Errorf("%s: %w", method, ctx.Err())
	}
}

func (conn *connection) forget(id int64) {
	conn.mutex.Lock()
	delete(conn.pending, id)
	conn.mutex.Unlock()
}

// notify sends a notification.
func (conn *connection) notify(method string, params any) error {
	encoded, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("encode %s params: %w", method, err)
	}
	return conn.write(rpcMessage{Method: method, Params: encoded})
}
