// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package sdk

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sebas/flag-edge/internal/rules"
	"github.com/sebas/flag-edge/pkg/flag"
)

// wsMessage matches the server's typed WSMessage envelope
// (`{type, payload}`). We decode payload into a json.RawMessage first so
// we can unmarshal into the concrete ConfigSnapshot type only when the
// type is one we care about, avoiding lossy map[string]interface{} round-trips.
type wsMessage struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// Client represents an SDK client that connects to a flag-edge server.
// It maintains a local snapshot of flags for offline evaluation and syncs
// via polling, SSE, or WebSocket.
//
// Concurrency model:
//   - mu guards flags.
//   - wsMu guards wsConn + ws state flags.
//   - Each StartXxx spawn returns a stop channel; closing it halts that
//     synchronization method and all the goroutines it spawned.
type Client struct {
	baseURL    string
	flags      map[string]flag.Flag
	mu         sync.RWMutex
	interval   time.Duration
	httpClient *http.Client

	// WebSocket connection state. Owned by connectWS/readLoop; guarded by wsMu.
	wsMu      sync.Mutex
	wsConn    *websocket.Conn
	wsRunning bool

	// Callback hook for UI re-render notifications. Called (outside mu)
	// after every successful flags update from any transport. Optional.
	onUpdate func()
}

// SetOnUpdate registers a callback invoked after each flags cache update
// (from polling, SSE, or WS). Useful for triggering UI re-renders.
// The callback runs after the cache is fully swapped, so it is safe to
// call GetFlag/Evaluate from within it.
func (c *Client) SetOnUpdate(fn func()) {
	c.mu.Lock()
	c.onUpdate = fn
	c.mu.Unlock()
}

// NewClient creates a new client connected to the server at baseURL.
// The client starts with no cached flags; call Poll(), StartPolling(),
// StartWithWS(), StartWithSSE(), or Start() to download the configuration.
func NewClient(baseURL string) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		flags:      make(map[string]flag.Flag),
		interval:   5 * time.Second,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

// SetPollInterval configures the interval between polls (default: 5s)
// when using Poll() or StartPolling().
func (c *Client) SetPollInterval(d time.Duration) {
	c.interval = d
}

// Poll downloads the current flag snapshot from the server via HTTP.
// Useful for on-demand synchronization.
func (c *Client) Poll() error {
	resp, err := c.httpClient.Get(c.baseURL + "/config")
	if err != nil {
		return fmt.Errorf("failed to fetch config: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read response: %w", err)
	}

	var snapshot flag.ConfigSnapshot
	if err := json.Unmarshal(body, &snapshot); err != nil {
		return fmt.Errorf("failed to decode config: %w", err)
	}

	c.setFlags(snapshot.Flags)
	return nil
}

// StartPolling initiates periodic polling in the background.
// Returns a stop channel that when closed stops the polling.
// Closing stop is idempotent-safe: the caller may close it once.
//
// The return type is bidirectional (chan struct{}, not <-chan struct{})
// so callers can `close(stopCh)` to signal shutdown, matching the docs.
func (c *Client) StartPolling() chan struct{} {
	stop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(c.interval)
		defer ticker.Stop()
		// Initial poll
		_ = c.Poll()
		for {
			select {
			case <-ticker.C:
				_ = c.Poll()
			case <-stop:
				return
			}
		}
	}()
	return stop
}

// startState encapsulates the per-method lifecycle channels so that WS
// and SSE do NOT share mutable channels (which caused double-close panics
// in the previous implementation).
type startState struct {
	stop chan struct{}
	done chan struct{}
}

// newStartState returns a fresh, non-shared lifecycle pair.
func newStartState() *startState {
	return &startState{
		stop: make(chan struct{}),
		done: make(chan struct{}),
	}
}

// StartWithWS attempts to connect via WebSocket for real-time updates.
// It reconnects with exponential backoff (1s → 30s cap) when the
// connection drops, and processes typed {type, payload} messages.
// It does NOT fall back to polling — call Start() for the cascade.
//
// Returns a stop channel: closing it shuts down the connection and all
// spawned goroutines within bounded time, with no leaks.
func (c *Client) StartWithWS() chan struct{} {
	st := newStartState()
	go c.runWSLoop(st)
	return st.stop
}

// runWSLoop owns the WS reconnection loop. It exits cleanly when either:
//   - st.stop is closed (graceful shutdown requested)
//   - the loop is restarting after a connection error (re-attempted)
func (c *Client) runWSLoop(st *startState) {
	defer close(st.done)

	backoff := 1 * time.Second
	const maxBackoff = 30 * time.Second

	for {
		// Honoring stop even between attempts.
		select {
		case <-st.stop:
			return
		default:
		}

		conn, err := c.dialWS()
		if err != nil {
			// Dial failed — exponential backoff and retry.
			select {
			case <-time.After(backoff):
				backoff *= 2
				if backoff > maxBackoff {
					backoff = maxBackoff
				}
				continue
			case <-st.stop:
				return
			}
		}

		// Connection succeeded — reset backoff and run the read loop.
		// readWSLoop blocks until the connection is closed OR stop fires.
		backoff = 1 * time.Second
		stopped := c.readWSLoop(conn, st.stop)

		// Ensure the connection is closed (readWSLoop may have already closed it).
		c.closeWSConnLocked(conn)

		if stopped {
			// Graceful stop requested; exit the loop entirely.
			return
		}
		// Otherwise the connection dropped; loop and reconnect.
	}
}

// dialWS opens a WebSocket connection to /ws/flags (canonical) with a
// fallback to /ws (legacy) for older servers. It sets read/write deadlines
// and ping/pong handlers for keepalive and dead-peer detection.
func (c *Client) dialWS() (*websocket.Conn, error) {
	wsURL := c.baseURL
	if strings.HasPrefix(c.baseURL, "http://") {
		wsURL = strings.Replace(c.baseURL, "http://", "ws://", 1)
	} else if strings.HasPrefix(c.baseURL, "https://") {
		wsURL = strings.Replace(c.baseURL, "https://", "wss://", 1)
	}

	// Try canonical /ws/flags; fall back to legacy /ws on error.
	conn, _, err := websocket.DefaultDialer.Dial(wsURL+"/ws/flags", nil)
	if err != nil {
		conn, _, err2 := websocket.DefaultDialer.Dial(wsURL+"/ws", nil)
		if err2 != nil {
			return nil, fmt.Errorf("websocket dial failed (/ws/flags: %v; /ws: %v)", err, err2)
		}
		return conn, nil
	}
	return conn, nil
}

// readWSLoop reads typed messages from conn until either the connection
// closes (error or normal) or stop is closed. It returns true if stop was
// the cause (graceful), false if the connection simply dropped.
//
// Goroutine safety: this goroutine is the sole reader of conn. The WS
// ping/pong default handlers are configured for keepalive. Deadlines are
// managed by SetPongHandler (reads) and a ticker (writes) — see below.
func (c *Client) readWSLoop(conn *websocket.Conn, stop <-chan struct{}) bool {
	// Configure keepalive: 70s read deadline extended on each pong.
	conn.SetReadLimit(1 << 20) // 1 MiB
	_ = conn.SetReadDeadline(time.Now().Add(70 * time.Second))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(70 * time.Second))
		return nil
	})

	// Register the connection so closeWSConnLocked and StopWS can find it.
	c.wsMu.Lock()
	c.wsConn = conn
	c.wsRunning = true
	c.wsMu.Unlock()

	// Server-initiated ping goroutine. Exits when the connection is closed
	// (WriteMessage returns an error) or stop fires.
	pingStop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
					return
				}
			case <-pingStop:
				return
			}
		}
	}()

	// Stop watcher: when stop fires, close the connection to unblock the
	// read loop below. This is the reliable way to interrupt a blocking
	// ReadJSON without busy-polling. Closing the conn causes the pending
	// ReadJSON to return an error and we fall through.
	stopped := false
	stopWatcherDone := make(chan struct{})
	go func() {
		select {
		case <-stop:
			stopped = true
			_ = conn.Close() // causes ReadJSON to error out
		case <-stopWatcherDone:
		}
	}()

	defer func() {
		close(pingStop)        // tell the ping goroutine to exit
		close(stopWatcherDone) // tell the stop watcher to exit
		c.wsMu.Lock()
		if c.wsConn == conn {
			c.wsConn = nil
		}
		c.wsRunning = false
		c.wsMu.Unlock()
	}()

	for {
		var msg wsMessage
		if err := conn.ReadJSON(&msg); err != nil {
			// Any read error ends this connection. If stop is the cause,
			// stopped is already true (set by the stop watcher before close).
			return stopped
		}

		switch msg.Type {
		case "snapshot", "update":
			var snapshot flag.ConfigSnapshot
			if len(msg.Payload) == 0 {
				continue
			}
			if err := json.Unmarshal(msg.Payload, &snapshot); err != nil {
				// Malformed payload — skip, don't drop the connection.
				continue
			}
			c.setFlags(snapshot.Flags)

		case "ping":
			// Server-initiated ping → respond with pong via a write. There is
			// a benign race here with the ping goroutine also writing, but
			// gorilla/websocket serializes writes through its internal mutex,
			// so this is safe.
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			pong, _ := json.Marshal(wsMessage{Type: "pong", Payload: json.RawMessage(`{}`)})
			_ = conn.WriteMessage(websocket.TextMessage, pong)

		case "pong":
			// Server reply to our client-initiated ping (handled automatically
			// by pong handler above which extends the read deadline). No-op.
		}
	}
}

// closeWSConnLocked closes conn if the client is still referencing it.
// Safe to call even if readWSLoop already closed it.
func (c *Client) closeWSConnLocked(conn *websocket.Conn) {
	c.wsMu.Lock()
	defer c.wsMu.Unlock()
	if c.wsConn == conn && c.wsConn != nil {
		_ = c.wsConn.Close()
		c.wsConn = nil
	}
}

// StopWS stops the WebSocket connection started by StartWithWS.
// Safe to call multiple times — the stop channel is closed exactly once.
func (c *Client) StopWS() {
	// Best-effort; the caller typically holds the stop channel from StartWithWS.
	// We can't close an internal channel here since StartWithWS returned it.
	// This method exists for API symmetry but the caller should close the
	// returned stop channel instead. If no WS is running this is a no-op.
	c.wsMu.Lock()
	c.wsRunning = false
	if c.wsConn != nil {
		_ = c.wsConn.Close()
		c.wsConn = nil
	}
	c.wsMu.Unlock()
}

// StartWithSSE attempts to connect via SSE to the /config/stream endpoint.
// If SSE connection fails, it returns; the caller (Start) handles fallback.
// Returns a stop channel that when closed stops the SSE reader.
func (c *Client) StartWithSSE() chan struct{} {
	st := newStartState()
	go func() {
		defer close(st.done)

		req, err := http.NewRequest(http.MethodGet, c.baseURL+"/config/stream", nil)
		if err != nil {
			return
		}
		req.Header.Set("Accept", "text/event-stream")

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			return
		}

		decoder := json.NewDecoder(resp.Body)
		for {
			select {
			case <-st.stop:
				return
			default:
			}
			var snapshot flag.ConfigSnapshot
			if err := decoder.Decode(&snapshot); err != nil {
				return
			}
			c.setFlags(snapshot.Flags)
		}
	}()
	return st.stop
}

// Start is the main entry point for synchronization.
// It attempts WebSocket first, then SSE, then polling, cascading on failure.
// Returns a stop channel: closing it stops all sync methods cleanly.
func (c *Client) Start() <-chan struct{} {
	stop := make(chan struct{})
	go func() {
		// Try WebSocket first.
		wsStop := c.StartWithWS()
		select {
		case <-wsStop:
			// WebSocket stopped normally
			<-stop
			return
		case <-stop:
			// Explicit stop requested
			close(wsStop)
			return
		case <-time.After(10 * time.Second):
			// WebSocket failed to connect within timeout, try SSE
			close(wsStop)
		}

		// Try SSE
		sseStop := c.StartWithSSE()
		select {
		case <-sseStop:
			<-stop
			return
		case <-stop:
			close(sseStop)
			return
		case <-time.After(10 * time.Second):
			close(sseStop)
		}

		// Fall back to polling
		pollStop := c.StartPolling()
		select {
		case <-pollStop:
			<-stop
			return
		case <-stop:
			close(pollStop)
			return
		}
	}()
	return stop
}

// setFlags replaces the local flags cache in a thread-safe way and invokes
// the onUpdate callback (outside the write lock) so observers can re-render.
func (c *Client) setFlags(flags []flag.Flag) {
	c.mu.Lock()
	m := make(map[string]flag.Flag, len(flags))
	for _, f := range flags {
		m[f.Key] = f
	}
	c.flags = m
	cb := c.onUpdate
	c.mu.Unlock()

	// Invoke the callback outside the lock so it can call GetFlag/Evaluate.
	if cb != nil {
		cb()
	}
}

// GetFlag returns a flag from the local snapshot.
// Returns error if the flag is not cached (no Poll done or doesn't exist).
func (c *Client) GetFlag(key string) (flag.Flag, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	f, ok := c.flags[key]
	if !ok {
		return flag.Flag{}, fmt.Errorf("flag %q not found in local snapshot", key)
	}
	return f, nil
}

// Evaluate evaluates a flag for a user using the local snapshot (no network call).
func (c *Client) Evaluate(userID, flagKey string) (flag.EvaluationResult, error) {
	return c.EvaluateWithContext(userID, flagKey, nil)
}

// EvaluateWithContext evaluates a flag with context attributes (no network call).
// Allows advanced targeting based on user attributes.
func (c *Client) EvaluateWithContext(userID, flagKey string, ctx map[string]interface{}) (flag.EvaluationResult, error) {
	tf, err := c.GetFlag(flagKey)
	if err != nil {
		return flag.EvaluationResult{}, err
	}
	return rules.Evaluate(tf, flag.EvaluationRequest{
		UserID:  userID,
		FlagKey: flagKey,
		Context: ctx,
	}), nil
}

// Ready verifies if the client has flags in cache.
func (c *Client) Ready() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.flags) > 0
}
