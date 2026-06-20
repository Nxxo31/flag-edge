# Requirements

## Functional Requirements

| ID | Requirement | Description | Status | Version |
|----|-------------|-------------|--------|---------|
| FR-01 | Flag Creation | Create feature flags with key, enabled status, and rollout percentage | ✅ Implemented | MVP V1 |
| FR-02 | Flag Retrieval | Get single flag by key or list all flags | ✅ Implemented | MVP V1 |
| FR-03 | Flag Update | Update existing flag properties (enabled, rollout percentage) | ✅ Implemented | MVP V1 |
| FR-04 | Flag Deletion | Delete flags by key | ✅ Implemented | MVP V1 |
| FR-05 | Local Evaluation | Evaluate flag state locally without network call | ✅ Implemented | MVP V1 |
| FR-06 | Config Sync | Download config snapshot from server to SDK | ✅ Implemented | MVP V1 |
| FR-07 | Polling Sync | Periodic background synchronization of config | ✅ Implemented | MVP V1 |
| FR-08 | Deterministic Rollout | Same user always gets same evaluation result | ✅ Implemented | MVP V1 |
| FR-09 | On-Demand Poll | Manual trigger to refresh SDK config cache | ✅ Implemented | MVP V1 |
| FR-10 | Auth Protection | Protect mutating endpoints with API key | ✅ Implemented | MVP V1 |
| FR-11 | Health Check | Public endpoint to verify server availability | ✅ Implemented | MVP V1 |
| FR-12 | Validation | Reject invalid rollout percentages (not 0-100) | ✅ Implemented | MVP V1 |
| FR-13 | Validation | Reject flags with empty keys | ✅ Implemented | MVP V1 |
| FR-14 | Duplicate Prevention | Prevent creating flags with duplicate keys | ✅ Implemented | MVP V1 |
| FR-15 | Server-side Eval | Endpoint to evaluate flags server-side (for debugging) | ✅ Implemented | MVP V1 |

## Non-Functional Requirements

| ID | Requirement | Target | Status | Version |
|----|-------------|--------|--------|---------|
| NFR-01 | Local Eval Latency | < 1ms per evaluation | ✅ Verified | MVP V1 |
| NFR-02 | Config Propagation | Changes visible to SDKs within 2x poll interval | ✅ Verified | MVP V1 |
| NFR-03 | Thread Safety | Safe concurrent access to store | ✅ Verified | MVP V1 |
| NFR-04 | SDK Offline | SDK functions with last known config when server is down | ✅ Verified | MVP V1 |
| NFR-05 | Build Simplicity | Single `go build` produces working binary | ✅ Verified | MVP V1 |
| NFR-06 | Test Coverage | Core logic (rules, store) at 100% coverage | ✅ Verified | MVP V1 |
| NFR-07 | API Response Time | Server responses < 100ms | ✅ Verified | MVP V1 |

## Deferred Requirements (V2/V3)

These requirements are out of scope for MVP V1:

| ID | Requirement | Target Version | Notes |
|----|-------------|----------------|-------|
| DR-01 | Real-time Updates | V2 | SSE/WebSocket streaming |
| DR-02 | Advanced Targeting | V2 | Attribute-based rules (country, device, etc.) |
| DR-03 | Sticky Bucketing | V2 | Consistent bucketing across related flags |
| DR-04 | Persistent Storage | V2 | Redis/Postgres for production |
| DR-05 | Experiment Analytics | V3 | A/B test statistical analysis |
| DR-06 | Multi-language SDKs | V3 | JavaScript, Python, Java, etc. |
| DR-07 | Admin Dashboard | V3 | Web UI for flag management |

## Acceptance Criteria (MVP V1)

### Server

- [ ] Server starts with `./flag-edge` on port 8080
- [ ] `GET /health` returns 200 without authentication
- [ ] `POST /flags` creates a flag when valid API key provided
- [ ] `POST /flags` returns 401 without valid API key
- [ ] `POST /flags` returns 400 for invalid rollout percentage
- [ ] `POST /flags` returns 400 for empty key
- [ ] `POST /flags` returns 409 for duplicate key
- [ ] `PUT /flags/{key}` updates existing flag
- [ ] `PUT /flags/{key}` returns 404 for non-existent flag
- [ ] `DELETE /flags/{key}` removes flag
- [ ] `DELETE /flags/{key}` returns 404 for non-existent flag
- [ ] `GET /flags` returns all flags
- [ ] `GET /flags/{key}` returns specific flag
- [ ] `GET /config` returns ConfigSnapshot for SDK
- [ ] `POST /evaluate` returns evaluation result

### SDK

- [ ] `sdk.NewClient(url)` creates client
- [ ] `client.Poll()` fetches config from /config endpoint
- [ ] `client.Evaluate(userID, flagKey)` returns result without network call
- [ ] `client.StartPolling(interval)` starts background polling
- [ ] Evaluation is deterministic (same user, same result)
- [ ] 100% rollout always returns enabled=true
- [ ] 0% rollout always returns enabled=false
- [ ] Disabled flag always returns enabled=false
- [ ] SDK works when server is unavailable (uses cache)

### Code Quality

- [ ] `make build` produces binary without errors
- [ ] `make test` runs all tests successfully
- [ ] `make fmt` formats code without changes needed
- [ ] `make vet` reports no issues
- [ ] 100% test coverage on rules and store packages