# Flag Edge

> Self-hosted feature flag service with local SDK evaluation for low-latency applications.

[![Build Status](https://img.shields.io/github/actions/workflow/status/sebas/flag-edge/ci.yml)](https://github.com/sebas/flag-edge/actions)
[![Go Report Card](https://goreportcard.com/badge/github.com/sebas/flag-edge)](https://goreportcard.com/report/github.com/sebas/flag-edge)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://github.com/sebas/flag-edge/blob/main/LICENSE)

## Overview

Flag Edge is a self-hosted feature flag service designed for teams that need low-latency flag evaluation without the cost or network dependency of commercial services like LaunchDarkly.

The key innovation is **local evaluation**: the SDK downloads a compiled configuration snapshot and evaluates flags locally (sub-millisecond, no network calls per evaluation). Configuration updates are propagated via periodic polling (or streaming in future versions).

## Architecture

```
┌─────────────────────┐       ┌──────────────────┐       ┌────────────────┐
│  Flag-Edge Server   │◄─────│  Admin API       │◄─────│  SDK / CLI     │
│  (Go + mux)         │       │  (HTTP: CRUD)    │       │  (any HTTP     │
│                     │       │                  │       │   client)      │
│  ┌──────────────┐   │       │  POST   /flags   │       │                │
│  │ Memory Store │   │       │  GET    /flags   │       │                │
│  │ (thread-safe)│   │       │  GET    /flags/:k  │      │                │
│  └──────────────┘   │       │  DELETE /flags/:k  │      │                │
│                     │       │  PATCH  /flags/:k  │      │                │
│  ┌──────────────┐   │       └──────────────────┘       └────────────────┘
│  │ Eval Engine  │   │
│  └──────────────┘   │       ┌──────────────────────┐
└─────────────────────┘       │ SDK Polling Endpoint │
                              │ GET /config (snapshot) │
                              └──────────────────────┘
```

### Key Components

- **Server**: HTTP API for managing flags (CRUD) and serving config snapshots
- **Store**: Thread-safe in-memory storage (Redis/Postgres planned for V2)
- **SDK**: Lightweight client that caches config and evaluates flags locally
- **Evaluation Engine**: Deterministic rollout using FNV-1a hash (sticky bucketing)

## Quick Start

### 1. Build from source

```bash
# Clone the repository
git clone https://github.com/sebas/flag-edge.git
cd flag-edge

# Build the binary
make build

# Or simply:
go build -o flag-edge .
```

### 2. Run the server

```bash
# Development mode (uses default API key)
make run-dev

# Or manually:
FLAGEDGE_API_KEY=dev-key-flag-edge-2026 PORT=8080 ./flag-edge
```

The server will start on `http://localhost:8080`

### 3. Use the Admin API

Create your first flag:

```bash
curl -X POST http://localhost:8080/flags \
  -H "Content-Type: application/json" \
  -H "X-API-Key: dev-key-flag-edge-2026" \
  -d '{
    "key": "welcome-banner",
    "enabled": true,
    "rolloutPercentage": 50
  }'
```

### 4. Use the SDK (from any HTTP client)

Get the configuration snapshot:

```bash
curl http://localhost:8080/config
```

Example response:
```json
{
  "flags": [
    {
      "key": "welcome-banner",
      "enabled": true,
      "rolloutPercentage": 50,
      "updatedAt": "2026-06-20T13:53:00Z"
    }
  ],
  "generated": "2026-06-20T13:53:00Z"
}
```

Evaluate a flag (simulating SDK local evaluation):

```bash
curl -X POST http://localhost:8080/evaluate \
  -H "Content-Type: application/json" \
  -H "X-API-Key: dev-key-flag-edge-2026" \
  -d '{
    "userId": "user-123",
    "flagKey": "welcome-banner"
  }'
```

## API Reference

### Admin Endpoints (require `X-API-Key` header)

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/health` | Health check |
| `GET` | `/flags` | List all flags |
| `GET` | `/flags/{key}` | Get specific flag |
| `POST` | `/flags` | Create new flag |
| `PUT` | `/flags/{key}` | Update existing flag |
| `DELETE` | `/flags/{key}` | Delete flag |
| `POST` | `/evaluate` | Evaluate flag (server-side, for debugging) |

### SDK Endpoints (public, no auth required)

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/config` | Get compiled configuration snapshot |
| `GET` | `/flags` | List flags (public for debugging) |
| `GET` | `/flags/{key}` | Get specific flag (public for debugging) |

## SDK Usage (Go)

```go
import (
	"github.com/sebas/flag-edge/internal/sdk"
)

func main() {
	// Create client
	client := sdk.NewClient("http://localhost:8080")
	
	// Initial sync
	if err := client.Poll(); err != nil {
		log.Fatalf("Failed to sync config: %v", err)
	}
	
	// Start background polling (optional)
	stop := client.StartPolling()
	defer close(stop)
	
	// Evaluate flags locally (NO network call)
	enabled, err := client.Evaluate("user-123", "welcome-banner")
	if err != nil {
		log.Fatalf("Evaluation failed: %v", err)
	}
	
	if enabled.Enabled {
		// Show welcome banner
	}
}
```

## Configuration

| Variable | Description | Default |
|----------|-------------|---------|
| `PORT` | Server port | `8080` |
| `FLAGEDGE_API_KEY` | API key for admin endpoints | `dev-key-flag-edge-2026` |

## Development

### Running Tests

```bash
# Run all tests
make test

# Run with verbose output
go test -v ./...
```

### Code Style

```bash
make fmt
make vet
```

## Roadmap

- **V1 (Current)**: CRUD API, SDK with local evaluation + polling, basic auth
- **V2**: Real-time updates (SSE/WebSocket), advanced targeting, sticky bucketing
- **V3**: SaaS dashboard, experiment analytics, multi-language SDKs

## Why Self-Hosted?

- **Zero network latency** for flag evaluations
- **No per-evaluation costs** (unlike commercial services)
- **Data sovereignty** - flags and evaluation logic stay on your infrastructure
- **Works offline** - SDK functions with last known good configuration
- **Simple to operate** - single binary, minimal dependencies

## License

MIT © 2026 Sebas. See [LICENSE](LICENSE) for details.