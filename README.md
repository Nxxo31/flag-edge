# Flag Edge

> Self-hosted feature flag service with local SDK evaluation for sub-millisecond latency.

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Go Version](https://img.shields.io/badge/Go-1.22+-00ADD8.svg)](https://golang.org/)
[![Build Status](https://img.shields.io/github/actions/workflow/status/Nxxo31/flag-edge/ci.yml)](https://github.com/Nxxo31/flag-edge/actions)
[![Go Report Card](https://goreportcard.com/badge/github.com/Nxxo31/flag-edge)](https://goreportcard.com/report/github.com/Nxxo31/flag-edge)

## Overview

Flag Edge is a self-hosted feature flag service designed for teams that need **low-latency flag evaluation** without the cost or network dependency of commercial services like LaunchDarkly.

The key innovation is **local evaluation**: the SDK downloads a compiled configuration snapshot and evaluates flags locally (sub-millisecond, no network calls per evaluation). Configuration updates are propagated via periodic polling.

## Features

- **Local Evaluation**: SDK evaluates flags without network calls (< 1ms latency)
- **Deterministic Rollout**: Same user always gets the same result (FNV-1a hash)
- **Simple Architecture**: Single binary, zero external dependencies
- **Open Source**: MIT licensed, fully self-hosted

## Architecture

```mermaid
graph TB
    subgraph SDK["Application (SDK)"]
        EVAL["Local Evaluator"]
        CACHE["Config Cache"]
    end

    SDK --> EVAL
    EVAL --> CACHE

    subgraph Server["Flag Edge Server"]
        API["HTTP API :8080"]
        STORE["Memory Store"]
        ENGINE["Rules Engine"]
    end

    API --> STORE
    API --> ENGINE

    SDK -.->|1. Poll /config| API
    SDK -.->|2. Update Cache| CACHE
```

## Quick Start

### 1. Build

```bash
git clone https://github.com/Nxxo31/flag-edge.git
cd flag-edge
go build -o flag-edge .
```

### 2. Run

```bash
# Development mode (uses default API key)
./flag-edge -addr=:8080

# Or with environment
ADDR=:8080 FLAGEDGE_API_KEY=my-secret-key ./flag-edge
```

### 3. Use the API

```bash
# Create a flag (requires auth)
curl -X POST http://localhost:8080/flags \
  -H "Content-Type: application/json" \
  -H "X-API-Key: dev-key-flag-edge-2026" \
  -d '{"key": "welcome-banner", "enabled": true, "rolloutPercentage": 50}'

# Get SDK config
curl http://localhost:8080/config

# Evaluate a flag
curl -X POST http://localhost:8080/evaluate \
  -H "Content-Type: application/json" \
  -H "X-API-Key: dev-key-flag-edge-2026" \
  -d '{"userId": "user-123", "flagKey": "welcome-banner"}'
```

### 4. Use the SDK

```go
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/Nxxo31/flag-edge/internal/sdk"
)

func main() {
	client := sdk.NewClient("http://localhost:8080")

	// Start background polling
	stopCh := client.StartPolling()
	defer close(stopCh)

	// Wait for initial sync
	time.Sleep(1 * time.Second)

	// Evaluate flag - NO NETWORK CALL
	result, err := client.Evaluate("user-123", "welcome-banner")
	if err != nil {
		log.Fatalf("Error: %v", err)
	}

	if result.Enabled {
		fmt.Println("Show welcome banner")
	}
}
```

## API Reference

### Public Endpoints (no auth)

| Method | Path | Description |
|--------|------|-------------|
| GET | `/health` | Health check |
| GET | `/flags` | List all flags |
| GET | `/flags/{key}` | Get flag by key |
| GET | `/config` | SDK config snapshot |

### Protected Endpoints (requires `X-API-Key`)

| Method | Path | Description |
|--------|------|-------------|
| POST | `/flags` | Create flag |
| PUT | `/flags/{key}` | Update flag |
| DELETE | `/flags/{key}` | Delete flag |
| POST | `/evaluate` | Server-side evaluation |

## Configuration

| Variable | Description | Default |
|----------|-------------|---------|
| `FLAGEDGE_API_KEY` | API key for protected endpoints | `dev-key-flag-edge-2026` |
| `ADDR` | Server listen address | `localhost:8080` |

## Development

```bash
# Run tests
make test

# Format code
make fmt

# Run development server
make run-dev
```

## Documentation

- [Architecture](docs/ARCHITECTURE.md) - System design and decisions
- [Requirements](docs/REQUIREMENTS.md) - Functional and non-functional requirements
- [API Reference](docs/API.md) - Complete API documentation
- [SDK Guide](docs/SDK.md) - Go SDK usage guide

## Roadmap

- **V1** ✅: CRUD + SDK with local evaluation + polling
- **V2** 🚧: Real-time updates (SSE/WebSocket), advanced targeting
- **V3** 📋: SaaS dashboard, experiment analytics, multi-language SDKs

## Contributing

Contributions are welcome! Please see [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.

## License

MIT License - see [LICENSE](LICENSE) for details.

---

**Author**: Sebastián Velasco Ocampo
**GitHub**: [Nxxo31](https://github.com/Nxxo31)