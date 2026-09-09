## PROJECT.md — Fuente de Verdad (OBLIGATORIO)
PROJECT.md es la **unica fuente de verdad** del estado, desarrollo y documentacion de este proyecto.
- Leer PROJECT.md ANTES de cualquier accion.
- Actualizar PROJECT.md DESPUES de cada desarrollo significativo.
- No crear .md separados para specs, docs o arquitectura — todo va en PROJECT.md.

# flag-edge — Contexto del agente

## Proyecto
Feature flag server con métricas A/B en tiempo real. V3 activa.
GitHub: https://github.com/Nxxo31/flag-edge

## Stack
- Go 1.22
- HTTP: gorilla/mux
- WebSocket: gorilla/websocket (SSE streaming)
- UUID: google/uuid
- Build: `go build -o flag-edge .`
- Verificación: LSP (gopls) + code review adversarial
- Puerto: 8080

## Endpoints principales
- GET /flags, POST /flags, PUT /flags/{key}, DELETE /flags/{key}
- GET /config (snapshot SDK), GET /config/stream (SSE real-time)
- POST /evaluate (evaluar flag por usuario)
- GET /metrics/dashboard, POST /metrics/events

## Estado actual
- ✅ V3 activa — métricas/stats, SDK client, server
- Binario compilado: ./flag-edge (no commitear)

## Reglas críticas
- No commitear binarios (flag-edge, flag-edge-bin)
- `go vet ./...` antes de cada commit
- Cambios en API → actualizar docs/API.md

## Loop de trabajo
1. `cat PROJECT.md` → verificar estado
2. Implementar → LSP (gopls) clean + `go build` exit 0 + code review passed
3. Commit atómico en español → push
