# Architecture

## Overview

Flag Edge is a self-hosted feature flag service designed for low-latency applications. The core innovation is **local evaluation**: the SDK downloads a compiled configuration snapshot once and evaluates flags locally without network calls.

## System Architecture

```mermaid
graph TB
    subgraph Client["Client Application"]
        SDK["Flag Edge SDK<br/>(Go)"]
        EVAL["Local Evaluator<br/>< 1ms"]
        CACHE["Config Cache"]
    end

    subgraph Server["Flag Edge Server"]
        API["HTTP API<br/>:8080"]
        ROUTES["Gorilla Mux"]
        MIDDLEWARE["Auth Middleware<br/>(X-API-Key)"]
        ENGINE["Rules Engine<br/>(FNV-1a Hash)"]
        STORE["Memory Store<br/>(thread-safe)"]
    end

    SDK -->|1. Poll /config| API
    SDK -->|2. Update Cache| CACHE
    SDK -->|3. Evaluate| EVAL
    EVAL -->|reads from| CACHE

    API --> ROUTES
    ROUTES --> MIDDLEWARE
    MIDDLEWARE -->|protected routes| ENGINE
    MIDDLEWARE -->|public routes| STORE
    ENGINE --> STORE
```

## Components

### 1. Server (`internal/server`)

HTTP API server built with Gorilla Mux.

| Layer | Responsibility |
|-------|---------------|
| Router | Route HTTP requests to handlers |
| Auth Middleware | Validate API keys for protected endpoints |
| Handlers | Process requests, call services, return responses |
| Logging | Request logging middleware |

**Public Endpoints** (no auth required):
- `GET /health` - Health check
- `GET /flags` - List all flags
- `GET /flags/{key}` - Get specific flag
- `GET /config` - Get config snapshot for SDKs

**Protected Endpoints** (require `X-API-Key`):
- `POST /flags` - Create flag
- `PUT /flags/{key}` - Update flag
- `DELETE /flags/{key}` - Delete flag
- `POST /evaluate` - Server-side evaluation (for debugging)

### 2. SDK (`internal/sdk`)

Client library for consuming Flag Edge in Go applications.

```mermaid
sequenceDiagram
    participant App as Application
    participant SDK as SDK Client
    participant Server as Flag Edge Server

    App->>SDK: NewClient(baseURL)
    App->>SDK: StartPolling(interval)
    SDK->>Server: GET /config
    Server-->>SDK: ConfigSnapshot
    SDK->>SDK: Update local cache

    loop Every interval
        SDK->>Server: GET /config
        Server-->>SDK: ConfigSnapshot
        SDK->>SDK: Update local cache
    end

    App->>SDK: Evaluate(userID, flagKey)
    SDK->>SDK: Local hash computation
    SDK-->>App: EvaluationResult
```

### 3. Evaluation Engine (`internal/rules`)

Deterministic flag evaluation using FNV-1a hash.

```mermaid
flowchart TD
    A["Evaluate(flag, userID)"] --> B{flag.Enabled?}
    B -->|false| C[Result: disabled]
    B -->|true| D{Rollout%?}
    D -->|100| E[Result: always_on]
    D -->|0| F[Result: rollout_zero]
    D -->|1-99| G["Compute FNV-1a(userID)"]
    G --> H["bucket = hash % 100"]
    H --> I{bucket < rollout%?}
    I -->|yes| J[Result: rollout = true]
    I -->|no| K[Result: rollout = false]
```

**Key Properties**:
- Deterministic: same user always gets same result
- Uniform distribution: hash ensures even bucket spread
- No network: evaluation is pure computation

### 4. Storage (`internal/store`)

Thread-safe in-memory storage with interface for future persistence.

```mermaid
classDiagram
    class Store {
        <<interface>>
        +CreateFlag(Flag) error
        +UpdateFlag(Flag) error
        +DeleteFlag(key string) error
        +GetFlag(key string) (Flag, error)
        +ListFlags() []Flag
    }

    class Memory {
        -mu sync.RWMutex
        -flags map[string]Flag
        +CreateFlag(Flag) error
        +UpdateFlag(Flag) error
        +DeleteFlag(key string) error
        +GetFlag(key string) (Flag, error)
        +ListFlags() []Flag
    }

    Store <|.. Memory
```

## Design Decisions

### Why Polling Instead of Streaming?

| Aspect | Polling | SSE/WebSocket |
|--------|---------|---------------|
| Complexity | Simple | Complex |
| Server requirements | Stateless | Stateful connections |
| Client requirements | Timer only | WebSocket client |
| Latency of updates | Interval-based | Immediate |
| Firewall friendliness | High | Medium |

**Decision for MVP**: Polling was chosen for simplicity and to meet the goal of a single binary with zero external dependencies. Streaming is planned for V2.

### Why Local Evaluation?

| Aspect | Local Eval | Server-side Eval |
|--------|------------|------------------|
| Latency per evaluation | < 1ms | 5-50ms+ |
| Network dependency | None after sync | Every evaluation |
| Server load | Minimal (sync only) | High (every eval) |
| Offline capability | Full | None |

**Decision**: Local evaluation is the core value proposition. Eliminates network latency and enables offline operation.

### Why In-Memory Storage for MVP?

- Zero external dependencies (single binary)
- Demonstrates architecture via Store interface
- Fast for development/testing
- Easy migration path to Redis/Postgres in V2

### Why Gorilla Mux?

- Simple, mature, well-tested router
- Subrouter support for middleware grouping
- No framework lock-in
- Matches project simplicity goals

## Data Flow

```mermaid
flowchart LR
    subgraph Admin["Admin Workflow"]
        A["./flag-edge"] --> B[POST /flags]
        B --> C[Store.CreateFlag]
        C --> D[Return 201]
    end

    subgraph SDK["SDK Workflow"]
        E[sdk.NewClient] --> F[client.Poll]
        F --> G[GET /config]
        G --> H[Parse ConfigSnapshot]
        H --> I[Update local cache]
        I --> J[client.Evaluate]
        J --> K[Local hash + comparison]
        K --> L[Return EvaluationResult]
    end

    subgraph Update["Config Update Flow"]
        M[Admin updates flag] --> N[PUT /flags/{key}]
        N --> O[Store.UpdateFlag]
        O --> P[Next poll sees change]
        P --> I
    end
```

## Package Structure

```
flag-edge/
├── main.go                 # Server entry point
├── internal/
│   ├── auth/auth.go       # API key middleware
│   ├── rules/evaluator.go  # Deterministic evaluation
│   ├── sdk/client.go       # Go SDK client
│   ├── server/server.go    # HTTP API server
│   └── store/memory.go     # In-memory storage
├── pkg/flag/flag.go        # Domain types
└── docs/                   # Documentation
```

## Trade-offs Summary

| Decision | Trade-off | Justification |
|----------|-----------|---------------|
| Polling | Update latency = poll interval | Simplicity, zero deps |
| Local eval | SDK must sync config | Sub-ms eval, offline ops |
| In-memory | Data lost on restart | Single binary MVP |
| No framework | More boilerplate | No lock-in, learn value |