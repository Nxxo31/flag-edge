# API Reference

## Base URL

```
http://localhost:8080
```

## Authentication

Protected endpoints require the `X-API-Key` header:

```bash
-H "X-API-Key: your-api-key"
```

Or via query parameter:

```
?api_key=your-api-key
```

**Default for development**: `dev-key-flag-edge-2026`

Set via environment variable `FLAGEDGE_API_KEY` for production.

## Endpoints

### Public Endpoints

#### GET /health

Health check endpoint. No authentication required.

**Response**

```json
{
  "status": "ok"
}
```

---

#### GET /flags

List all feature flags.

**Response** `200 OK`

```json
[
  {
    "key": "welcome-banner",
    "enabled": true,
    "rolloutPercentage": 50,
    "updatedAt": "2026-06-20T13:53:00Z"
  },
  {
    "key": "dark-mode",
    "enabled": false,
    "rolloutPercentage": 100,
    "updatedAt": "2026-06-20T12:00:00Z"
  }
]
```

---

#### GET /flags/{key}

Get a specific flag by key.

**Parameters**

| Name | In | Type | Required | Description |
|------|----|------|----------|-------------|
| key | path | string | Yes | Unique flag identifier |

**Response** `200 OK`

```json
{
  "key": "welcome-banner",
  "enabled": true,
  "rolloutPercentage": 50,
  "updatedAt": "2026-06-20T13:53:00Z"
}
```

**Error Responses**

- `404 Not Found` - Flag does not exist

---

#### GET /config

Get compiled configuration snapshot for SDK consumption. Returns all flags with metadata.

**Response** `200 OK`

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

**Headers**

```
Content-Type: application/json
Cache-Control: no-cache
```

---

### Protected Endpoints

#### POST /flags

Create a new feature flag. Requires authentication.

**Request Body**

```json
{
  "key": "new-feature",
  "enabled": true,
  "rolloutPercentage": 25
}
```

| Field | Type | Required | Constraints | Description |
|-------|------|----------|-------------|-------------|
| key | string | Yes | Non-empty | Unique identifier |
| enabled | boolean | No | - | Default: false |
| rolloutPercentage | integer | No | 0-100 | Default: 0 |

**Response** `201 Created`

```json
{
  "key": "new-feature",
  "enabled": true,
  "rolloutPercentage": 25,
  "updatedAt": "2026-06-20T13:53:00Z"
}
```

**Error Responses**

- `400 Bad Request` - Invalid input (empty key, invalid percentage)
- `401 Unauthorized` - Missing or invalid API key
- `409 Conflict` - Flag with key already exists

---

#### PUT /flags/{key}

Update an existing flag. Requires authentication.

**Parameters**

| Name | In | Type | Required | Description |
|------|----|------|----------|-------------|
| key | path | string | Yes | Unique flag identifier |

**Request Body**

```json
{
  "enabled": false,
  "rolloutPercentage": 75
}
```

| Field | Type | Required | Constraints | Description |
|-------|------|----------|-------------|-------------|
| enabled | boolean | No | - | Toggle flag state |
| rolloutPercentage | integer | No | 0-100 | Change rollout |

**Response** `200 OK`

```json
{
  "key": "welcome-banner",
  "enabled": false,
  "rolloutPercentage": 75,
  "updatedAt": "2026-06-20T14:00:00Z"
}
```

**Error Responses**

- `400 Bad Request` - Invalid input
- `401 Unauthorized` - Missing or invalid API key
- `404 Not Found` - Flag does not exist

---

#### DELETE /flags/{key}

Delete a flag. Requires authentication.

**Parameters**

| Name | In | Type | Required | Description |
|------|----|------|----------|-------------|
| key | path | string | Yes | Unique flag identifier |

**Response** `204 No Content`

**Error Responses**

- `401 Unauthorized` - Missing or invalid API key
- `404 Not Found` - Flag does not exist

---

#### POST /evaluate

Evaluate a flag for a specific user. Server-side evaluation for debugging. Requires authentication.

**Request Body**

```json
{
  "userId": "user-123",
  "flagKey": "welcome-banner"
}
```

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| userId | string | Yes | User identifier |
| flagKey | string | Yes | Flag to evaluate |

**Response** `200 OK`

```json
{
  "enabled": true,
  "reason": "rollout"
}
```

**Evaluation Reasons**

| Reason | Description |
|--------|-------------|
| `always_on` | Flag enabled with 100% rollout |
| `rollout_zero` | Flag enabled but 0% rollout |
| `flag_disabled` | Flag is disabled |
| `rollout` | Evaluated via percentage rollout |

**Error Responses**

- `400 Bad Request` - Missing userId or flagKey
- `401 Unauthorized` - Missing or invalid API key
- `404 Not Found` - Flag does not exist

---

#### GET /ws/flags

WebSocket bidirectional streaming endpoint for real-time flag configuration updates (V5). The legacy `/ws` path is an alias and routes to the same handler.

**Protocol**

The server sends typed `{type, payload}` JSON messages on the WebSocket:

**Server → Client**

| type       | payload          | description                                   |
|------------|------------------|-----------------------------------------------|
| `snapshot` | `ConfigSnapshot` | Full config on connect (initial sync)         |
| `update`   | `ConfigSnapshot` | Broadcast after any flag mutation (CRUD)      |
| `pong`     | `{}`             | Reply to a client `ping` keepalive            |

**Client → Server**

| type        | payload | description                               |
|-------------|---------|-------------------------------------------|
| `ping`      | `{}`    | Client-initiated keepalive probe          |
| `subscribe` | `{}`    | Reserved (future subset filtering); no-op |

**ConfigSnapshot**

```json
{
  "flags": [ { "key": "...", "enabled": true, "rolloutPercentage": 50 } ],
  "generated": "2026-08-03T12:00:00Z"
}
```

**Heartbeat**

- Server-initiated: server sends a WebSocket `ping` control frame every 60s; the client `pong` handler extends the read deadline to 70s.
- Client-initiated: the client may send an `application-level` `{"type":"ping"}` message; the server replies `{"type":"pong","payload":{}}`.
- If no pong is received within the 70s read deadline, the connection is closed and the client reconnects with exponential backoff (1s → 30s cap).

**Example — wscat**

```bash
# Install wsca: npm i -g wscat
wscat -c http://localhost:8080/ws/flags
# Server immediately sends:
# {"type":"snapshot","payload":{"flags":[...],"generated":"..."}}
# Send a keepalive ping:
> {"type":"ping"}
# Server replies:
# < {"type":"pong","payload":{}}
# Mutate a flag (e.g. POST /flags) → server broadcasts:
# < {"type":"update","payload":{"flags":[...],"generated":"..."}}
```

**Example — Go SDK**

```go
client := sdk.NewClient("http://localhost:8080")
stop := client.StartWithWS() // WebSocket + exponential backoff reconnect
defer close(stop)
// Evaluate locally from the cached snapshot
result, _ := client.Evaluate("user-123", "welcome-banner")
```

---

#### GET /config/stream

Server-Sent Events streaming endpoint for real-time config updates (V2, retained for clients without WebSocket support). Logs each `ConfigSnapshot` as a JSON-encoded line; a new client receives the initial snapshot on connect, followed by one line per flag mutation.

The SDK's `Start()` cascades `ws → sse → polling` transparently, so SSE clients with a WebSocket-capable server will use WS instead.

---

## Example Usage

### Create a Flag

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

### List All Flags

```bash
curl http://localhost:8080/flags
```

### Get SDK Config

```bash
curl http://localhost:8080/config
```

### Evaluate a Flag

```bash
curl -X POST http://localhost:8080/evaluate \
  -H "Content-Type: application/json" \
  -H "X-API-Key: dev-key-flag-edge-2026" \
  -d '{
    "userId": "user-123",
    "flagKey": "welcome-banner"
  }'
```

### Update a Flag

```bash
curl -X PUT http://localhost:8080/flags/welcome-banner \
  -H "Content-Type: application/json" \
  -H "X-API-Key: dev-key-flag-edge-2026" \
  -d '{
    "enabled": false,
    "rolloutPercentage": 25
  }'
```

### Delete a Flag

```bash
curl -X DELETE http://localhost:8080/flags/welcome-banner \
  -H "X-API-Key: dev-key-flag-edge-edge-2026"
```