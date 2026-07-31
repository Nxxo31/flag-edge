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

// Client represents an SDK client that connects to a flag-edge server.
// It maintains a local snapshot of flags for offline evaluation and syncs
// via polling, SSE, or WebSocket.
type Client struct {
	baseURL    string
	flags      map[string]flag.Flag
	mu         sync.RWMutex
	interval   time.Duration
	httpClient *http.Client

	// WebSocket fields
	wsConn       *websocket.Conn
	wsMu         sync.RWMutex
	wsDoneChan   chan struct{}
	wsStopChan   chan struct{}
	wsRetryAfter time.Duration
}

// NewClient creates a new client connected to the server at baseURL.
// The client starts with no cached flags; call Poll(), StartPolling(),
// StartWithWS(), StartWithSSE(), or Start() to download the configuration.
func NewClient(baseURL string) *Client {
	return &Client{
		baseURL:      strings.TrimRight(baseURL, "/"),
		flags:        make(map[string]flag.Flag),
		interval:     5 * time.Second,
		httpClient:   &http.Client{Timeout: 10 * time.Second},
		wsDoneChan:   make(chan struct{}),
		wsStopChan:   make(chan struct{}),
		wsRetryAfter: 1 * time.Second,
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
func (c *Client) StartPolling() <-chan struct{} {
	stop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(c.interval)
		defer ticker.Stop()
		// Initial poll
		c.Poll()
		for {
			select {
			case <-ticker.C:
				c.Poll()
			case <-stop:
				return
			}
		}
	}()
	return stop
}

// StartWithWS attempts to connect via WebSocket for real-time updates.
// If WebSocket connection fails, it falls back to polling.
// Returns a stop channel that when closed stops the WS/polling.
func (c *Client) StartWithWS() <-chan struct{} {
	stop := make(chan struct{})
	go func() {
		defer func() { close(c.wsDoneChan) }()
		for {
			select {
			case <-c.wsStopChan:
				return
			default:
				// Try to establish WebSocket connection
				if err := c.connectWS(); err != nil {
					// WebSocket failed, fall back to polling for this interval
					time.Sleep(c.wsRetryAfter)
					// Exponential backoff up to 30 seconds
					if c.wsRetryAfter < 30*time.Second {
						c.wsRetryAfter *= 2
					}
					continue
				}
				// Reset backoff on successful connection
				c.wsRetryAfter = 1 * time.Second
				// Wait until stopped
				<-c.wsStopChan
				return
			}
		}
	}()
	return stop
}

// StartWithSSE attempts to connect via SSE to the /config/stream endpoint.
// If SSE connection fails, it falls back to polling.
// Returns a stop channel that when closed stops the SSE/polling.
func (c *Client) StartWithSSE() <-chan struct{} {
	stop := make(chan struct{})
	go func() {
		defer func() { close(c.wsDoneChan) }()
		for {
			select {
			case <-c.wsStopChan:
				return
			default:
				// Try to establish SSE connection
				if err := c.connectSSE(); err != nil {
					// SSE failed, fall back to polling for this interval
					time.Sleep(c.wsRetryAfter)
					// Exponential backoff up to 30 seconds
					if c.wsRetryAfter < 30*time.Second {
						c.wsRetryAfter *= 2
					}
					continue
				}
				// Reset backoff on successful connection
				c.wsRetryAfter = 1 * time.Second
				// Wait until stopped
				<-c.wsStopChan
				return
			}
		}
	}()
	return stop
}

// Start is the main entry point for synchronization.
// It attempts WebSocket first, then SSE, then polling.
// Returns a stop channel that when closed stops all sync methods.
func (c *Client) Start() <-chan struct{} {
	stop := make(chan struct{})
	go func() {
		// Try WebSocket first
		wsStop := c.StartWithWS()
		select {
		case <-wsStop:
			// WebSocket stopped normally
			<-stop
			return
		case <-stop:
			// Explicit stop requested
			c.StopWS()
			return
		case <-time.After(10 * time.Second):
			// WebSocket failed to connect within timeout, try SSE
			c.StopWS()
			sseStop := c.StartWithSSE()
			select {
			case <-sseStop:
				// SSE stopped normally
				<-stop
				return
			case <-stop:
				// Explicit stop requested
				c.StopWS()
				return
			case <-time.After(10 * time.Second):
				// SSE failed to connect within timeout, fall back to polling
				c.StopWS()
				pollStop := c.StartPolling()
				select {
				case <-pollStop:
					// Polling stopped normally
					<-stop
					return
				case <-stop:
					// Explicit stop requested
					return
				}
			}
		}
	}()
	return stop
}

// StopWS stops the WebSocket connection.
func (c *Client) StopWS() {
	close(c.wsStopChan)
	<-c.wsDoneChan
	c.closeWSConnection()
}

// connectWS establishes a WebSocket connection and subscribes to config updates.
func (c *Client) connectWS() error {
	// Dial WebSocket
	wsURL := c.baseURL
	if strings.HasPrefix(c.baseURL, "http://") {
		wsURL = strings.Replace(c.baseURL, "http://", "ws://", 1)
	} else if strings.HasPrefix(c.baseURL, "https://") {
		wsURL = strings.Replace(c.baseURL, "https://", "wss://", 1)
	}
	wsURL += "/ws"

	wsConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return fmt.Errorf("websocket dial failed: %w", err)
	}

	c.wsMu.Lock()
	c.wsConn = wsConn
	c.wsMu.Unlock()

	// Initial config will be sent by server upon connection
	// Handle incoming messages
	go c.readWSMessages()

	return nil
}

// connectSSE attempts to connect via SSE to /config/stream.
func (c *Client) connectSSE() error {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+"/config/stream", nil)
	if err != nil {
		return fmt.Errorf("sse request failed: %w", err)
	}
	req.Header.Set("Accept", "text/event-stream")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("sse do failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("sse returned status %d", resp.StatusCode)
	}

	go func() {
		defer func() { close(c.wsDoneChan) }()
		decoder := json.NewDecoder(resp.Body)
		for {
			select {
			case <-c.wsStopChan:
				return
			default:
				var snapshot flag.ConfigSnapshot
				if err := decoder.Decode(&snapshot); err != nil {
					// If decoding fails, we'll retry connection
					return
				}
				c.setFlags(snapshot.Flags)
			}
		}
	}()
	return nil
}

// readWSMessages handles incoming WebSocket messages.
func (c *Client) readWSMessages() {
	defer c.closeWSConnection()

	for {
		select {
		case <-c.wsStopChan:
			return
		default:
			var msg wsMessage
			err := c.wsConn.ReadJSON(&msg)
			if err != nil {
				if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
					// Connection closed, will retry
					return
				}
				continue
			}

			switch msg.Type {
			case "config", "update":
				if data, ok := msg.Data.(map[string]interface{}); ok {
					var snapshot flag.ConfigSnapshot
					if err := mapToConfigSnapshot(data, &snapshot); err != nil {
						continue
					}
					c.setFlags(snapshot.Flags)
				}
			case "ping":
				// Respond with pong (handled automatically)
			}
		}
	}
}

// closeWSConnection safely closes the WebSocket connection.
func (c *Client) closeWSConnection() {
	c.wsMu.Lock()
	if c.wsConn != nil {
		c.wsConn.Close()
		c.wsConn = nil
	}
	c.wsMu.Unlock()
}

// setFlags replaces the local flags cache in a thread-safe way.
func (c *Client) setFlags(flags []flag.Flag) {
	c.mu.Lock()
	defer c.mu.Unlock()
	m := make(map[string]flag.Flag, len(flags))
	for _, f := range flags {
		m[f.Key] = f
	}
	c.flags = m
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

// Helper types and functions for WebSocket messaging

type wsMessage struct {
	Type string      `json:"type"`
	Data interface{} `json:"data,omitempty"`
}

// mapToConfigSnapshot converts a map to ConfigSnapshot.
func mapToConfigSnapshot(data map[string]interface{}, out *flag.ConfigSnapshot) error {
	// Handle Flags
	if flagsData, ok := data["flags"].([]interface{}); ok {
		var flags []flag.Flag
		for _, fData := range flagsData {
			if fMap, ok := fData.(map[string]interface{}); ok {
				var flagObj flag.Flag
				if err := mapToFlag(fMap, &flagObj); err != nil {
					continue
				}
				flags = append(flags, flagObj)
			}
		}
		out.Flags = flags
	}

	// Handle Generated
	if genData, ok := data["generated"].(string); ok {
		if t, err := time.Parse(time.RFC3339, genData); err == nil {
			out.Generated = t
		}
	}

	return nil
}

// mapToFlag converts a map to Flag.
func mapToFlag(data map[string]interface{}, out *flag.Flag) error {
	if key, ok := data["key"].(string); ok {
		out.Key = key
	}
	if enabled, ok := data["enabled"].(bool); ok {
		out.Enabled = enabled
	}
	if rollout, ok := data["rolloutPercentage"].(float64); ok {
		out.RolloutPercentage = int(rollout)
	}
	if segRulesData, ok := data["segRules"].([]interface{}); ok {
		var segRules []flag.SegRule
		for _, srData := range segRulesData {
			if srMap, ok := srData.(map[string]interface{}); ok {
				var segRule flag.SegRule
				if err := mapToSegRule(srMap, &segRule); err != nil {
					continue
				}
				segRules = append(segRules, segRule)
			}
		}
		out.SegRules = segRules
	}
	if match, ok := data["segRulesMatch"].(string); ok {
		out.SegRulesMatch = match
	}
	if salt, ok := data["salt"].(string); ok {
		out.Salt = salt
	}
	if updatedAt, ok := data["updatedAt"].(string); ok {
		if t, err := time.Parse(time.RFC3339, updatedAt); err == nil {
			out.UpdatedAt = t
		}
	}
	return nil
}

// mapToSegRule converts a map to SegRule.
func mapToSegRule(data map[string]interface{}, out *flag.SegRule) error {
	if field, ok := data["field"].(string); ok {
		out.Field = field
	}
	if op, ok := data["operator"].(string); ok {
		out.Operator = op
	}
	if value, ok := data["value"]; ok {
		out.Value = value
	}
	return nil
}
