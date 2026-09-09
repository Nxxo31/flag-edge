# SDK Documentation

## Overview

The Flag Edge Go SDK provides local feature flag evaluation with sub-millisecond latency and optional background synchronization.

## Installation

```bash
go get github.com/Nxxo31/flag-edge/internal/sdk
```

## Quick Start

```go
package main

import (
	"fmt"
	"log"

	"github.com/Nxxo31/flag-edge/internal/sdk"
)

func main() {
	// Create client pointing to server
	client := sdk.NewClient("http://localhost:8080")

	// Initial sync
	if err := client.Poll(); err != nil {
		log.Fatalf("Failed to sync: %v", err)
	}

	// Or start background polling
	stopCh := client.StartPolling()
	defer close(stopCh)

	// Evaluate - NO NETWORK CALL
	result, err := client.Evaluate("user-123", "welcome-banner")
	if err != nil {
		log.Fatalf("Evaluation failed: %v", err)
	}

	if result.Enabled {
		fmt.Println("Show welcome banner")
	} else {
		fmt.Printf("Flag disabled: %s\n", result.Reason)
	}
}
```

## API Reference

### NewClient

```go
func NewClient(baseURL string) *Client
```

Creates a new SDK client. The client starts with an empty cache; call `Poll()` or `StartPolling()` to sync configuration.

**Parameters**

| Name | Type | Description |
|------|------|-------------|
| baseURL | string | Base URL of the Flag Edge server (e.g., `http://localhost:8080`) |

**Returns**

`Client` - A new SDK client instance.

---

### Poll

```go
func (c *Client) Poll() error
```

Downloads the current configuration snapshot from the server and updates the local cache. This is a network call.

**Returns**

`error` - nil on success, error description on failure.

**Example**

```go
if err := client.Poll(); err != nil {
    log.Printf("Sync failed: %v", err)
}
```

---

### StartPolling

```go
func (c *Client) StartPolling() <-chan struct{}
```

Starts background polling at the configured interval (default: 5 seconds). Performs an immediate first poll.

**Returns**

`<-chan struct{}` - A stop channel. Close this channel to stop polling.

**Example**

```go
stopCh := client.StartPolling()

// Later, to stop:
close(stopCh)
```

---

### SetPollInterval

```go
func (c *Client) SetPollInterval(d time.Duration)
```

Configures the polling interval for `StartPolling()`.

**Parameters**

| Name | Type | Description |
|------|------|-------------|
| d | time.Duration | Interval between polls |

**Example**

```go
client.SetPollInterval(10 * time.Second) // Poll every 10 seconds
```

---

### Evaluate

```go
func (c *Client) Evaluate(userID, flagKey string) (flag.EvaluationResult, error)
```

Evaluates a flag for a user using the local cache. **No network call is made.**

**Parameters**

| Name | Type | Description |
|------|------|-------------|
| userID | string | Unique user identifier |
| flagKey | string | Flag key to evaluate |

**Returns**

`flag.EvaluationResult` - Contains `Enabled` (bool) and `Reason` (string).

`error` - nil if flag found, error if not in cache.

**Example**

```go
result, err := client.Evaluate("user-123", "new-checkout-flow")
if err != nil {
    log.Printf("Flag not in cache: %v", err)
    return
}

if result.Enabled {
    // Show new checkout flow
    switch result.Reason {
    case "always_on":
        fmt.Println("100% rollout")
    case "rollout":
        fmt.Println("Percentage-based rollout")
    }
}
```

---

### GetFlag

```go
func (c *Client) GetFlag(key string) (flag.Flag, error)
```

Retrieves a flag definition from the local cache.

**Parameters**

| Name | Type | Description |
|------|------|-------------|
| key | string | Flag key |

**Returns**

`flag.Flag` - The flag definition.

`error` - nil if found, error if not in cache.

---

### Ready

```go
func (c *Client) Ready() bool
```

Checks if the client has received at least one configuration update.

**Returns**

`bool` - true if cache is populated, false otherwise.

---

### StartWithWS (V5)

```go
func (c *Client) StartWithWS() chan struct{}
```

Connects to the server's `/ws/flags` WebSocket endpoint (with fallback to the legacy `/ws` path) and streams `snapshot`/`update` messages into the local cache. Reconnects automatically with exponential backoff (1s → 30s cap) on connection loss. Does **not** fall back to other transports — use `Start()` for the full cascade.

The server sends a `snapshot` immediately on connect, then `update` on every flag mutation. A server-initiated ping arrives every 60s; the client pong handler extends the read deadline. If the server sends an application-level `{"type":"ping"}`, the client responds `{"type":"pong"}`.

**Returns**

`chan struct{}` - A stop channel. Close it to shut down the connection and all spawned goroutines cleanly.

**Example**

```go
stop := client.StartWithWS()
defer close(stop)
```

---

### StartWithSSE (V2)

```go
func (c *Client) StartWithSSE() chan struct{}
```

Connects to `/config/stream` (Server-Sent Events) and streams `ConfigSnapshot` JSON entries into the local cache. Returns if the SSE connection fails (the caller or `Start()` handles fallback).

**Returns**

`chan struct{}` - A stop channel.

---

### Start (recommended)

```go
func (c *Client) Start() <-chan struct{}
```

High-level orchestrator that cascades `WebSocket → SSE → polling`, waiting up to 10 seconds per transport before falling back. This is the recommended entry point for background sync — clients with a WebSocket-capable server get push updates; clients behind restrictive proxies transparently degrade to SSE then polling.

**Returns**

`<-chan struct{}` - A stop channel. Close it to stop all active sync methods cleanly.

**Example**

```go
stop := client.Start()
defer close(stop)
result, _ := client.Evaluate("user-123", "welcome-banner")
```

---

### StopWS

```go
func (c *Client) StopWS()
```

Best-effort stop of an active WebSocket connection. Prefer closing the stop channel returned by `StartWithWS()`/`Start()`. Safe to call multiple times; no-op if no WS is running.

---

### SetOnUpdate

```go
func (c *Client) SetOnUpdate(fn func())
```

Registers a callback invoked after every successful local-cache update from any transport (polling, SSE, or WebSocket). Useful for triggering UI re-renders. The callback runs after the cache is fully swapped, so it is safe to call `GetFlag`/`Evaluate` from within it.

**Example**

```go
client.SetOnUpdate(func() {
    fmt.Println("flags updated — re-render")
})
```

---

## Evaluation Reasons

| Reason | Description |
|--------|-------------|
| `always_on` | Flag is enabled with 100% rollout |
| `rollout_zero` | Flag is enabled with 0% rollout |
| `flag_disabled` | Flag has `enabled=false` |
| `rollout` | Evaluated via percentage rollout (bucket < percentage) |

## Evaluation Algorithm

```mermaid
flowchart TD
    A[Evaluate] --> B{flag.enabled?}
    B -->|false| C[disabled]
    B -->|true| D{rollout% = 100?}
    D -->|yes| E[always_on]
    D -->|no| F{rollout% = 0?}
    F -->|yes| G[rollout_zero]
    F -->|no| H[Compute FNV-1a hash of userID]
    H --> I[bucket = hash % 100]
    I --> J{bucket < rollout%?}
    J -->|yes| K[rollout: true]
    J -->|no| L[rollout: false]
```

The hash is deterministic, ensuring the same user always receives the same evaluation result.

## Configuration

| Environment Variable | Description | Default |
|---------------------|-------------|---------|
| (none for SDK) | Server URL passed to NewClient | - |

The SDK is configured entirely through code. Server connection is configured when creating the client.

## Error Handling

```go
result, err := client.Evaluate("user-123", "flag-key")
if err != nil {
    if strings.Contains(err.Error(), "not found") {
        // Flag not in local cache - SDK not synced or flag doesn't exist
        fmt.Println("Flag not available. Call Poll() first.")
    }
    return
}
```

## Thread Safety

The SDK client is safe for concurrent use from multiple goroutines. All methods use appropriate mutex locking.

## Offline Behavior

If the server becomes unavailable after an initial sync, the SDK continues to function using the last known configuration. `Poll()` will return an error, but `Evaluate()` will continue to work.

```go
// Initial sync
client.Poll()

// Server goes down...

// Still works with cached config
result, _ := client.Evaluate("user-123", "flag-key")
```

## Complete Example

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Nxxo31/flag-edge/internal/sdk"
)

func main() {
	// Create and configure client
	baseURL := os.Getenv("FLAGEDGE_URL")
	if baseURL == "" {
		baseURL = "http://localhost:8080"
	}

	client := sdk.NewClient(baseURL)
	client.SetPollInterval(10 * time.Second)

	// Start background polling
	stopCh := client.StartPolling()

	// Graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	<-sigCh
	fmt.Println("\nShutting down...")
	close(stopCh)

	// Example: Check a feature flag
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Poll synchronously for this example
	if err := client.Poll(); err != nil {
		log.Printf("Poll failed: %v", err)
	}

	if client.Ready() {
		result, err := client.Evaluate("user-1", "dark-mode")
		if err != nil {
			log.Printf("Evaluation error: %v", err)
		} else {
			fmt.Printf("dark-mode enabled: %v (%s)\n", result.Enabled, result.Reason)
		}
	}
}
```