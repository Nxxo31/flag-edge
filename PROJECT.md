# PROJECT.md — Flag Edge

> **Estado:** RELEASED ✅ | **Versión:** 1.0 (tag v1.0) | **Última actualización:** 2026-08-04

---

## 🎯 Objetivo Principal

Servicio de feature flags self-hosted con evaluación local en el SDK (sub-milisegundo, sin red por evaluación), streaming de configuración en tiempo real vía SSE, multi-tenancy con JWT auth y dashboard de métricas A/B — alternativo a LaunchDarkly sin latencia de red ni costo a escala.

## 🎯 Objetivos Secundarios

1. Evaluación de flags en el SDK cliente sin llamada de red por decisión (< 1ms)
2. Streaming de cambios de configuración en tiempo real vía SSE (`/config/stream`)
3. Segmentación avanzada con sticky bucketing determinista por flag
4. Dashboard de métricas A/B con Z-test estadístico y cálculo de significancia
5. Multi-tenancy con autenticación JWT y audit log por inquilino

---

## 📐 Arquitectura

### Stack Tecnológico

| Capa | Tecnología | Versión | Propósito |
|------|-----------|---------|-----------|
| Lenguaje | Go | 1.22 | Concurrencia nativa; el cuello de botella real es distribución de config, no cómputo |
| Base de datos | SQLite | mattn/go-sqlite3 | Persistencia embebida, single-file, sin servidor externo |
| Auth | golang-jwt/v5 | 5.x | JWT multi-tenant con scopes por rol |
| Streaming | SSE (net/http stdlib) | 1.22 | Updates en tiempo real; fallback automático a polling |
| Testing | testing stdlib + integration | 1.22 | Tests de unidad por paquete + tests de integración server+SDK |
| Auditoría | internal/audit | — | Audit log por mutación de flags |

### Diagrama de Arquitectura

```
┌─────────────────────────────────────────────────────┐
│              Capa CLIENTE — SDK (Go)                 │
│  [client.go] → evaluación local sin red              │
│    polling (V1) + SSE fallback (V2) + EvaluateWithCtx│
├─────────────────────────────────────────────────────┤
│                  Capa LÓGICA                         │
│  [server] → [rules/evaluator] → [auth/jwt] → [audit] │
│  [metrics/handler] → dashboard A/B (Z-test)           │
│  [store/memory|sqlite] — fuente de verdad              │
├─────────────────────────────────────────────────────┤
│                  Capa DATOS                          │
│   [SQLite] (migraciones SQL) — flags, eventos, tenancies│
└─────────────────────────────────────────────────────┘
```

### Flujo de Datos

```
[Admin API] → [Auth JWT] → [Store (SQLite)] → [rules/evaluator compila config snapshot]
  → [/config stream via SSE] → [SDK local cache] → [EvaluateWithContext (sub-ms, sin red)]
[Eventos de exposición/conversión] → [/metrics/events] → [metrics/store] → [dashboard Z-test]
```

---

## 📊 Matriz de Trazabilidad

| Req ID | Descripción | Componente | Estado | Verificación |
|--------|-------------|------------|--------|--------------|
| R-01 | CRUD de feature flags con rollout por porcentaje | internal/server, internal/store | ✅ | server_test.go, sqlite_test.go |
| R-02 | SDK evalúa flags localmente sin red | internal/sdk/client.go | ✅ | sdk_integration_test.go |
| R-03 | Polling de config en background | internal/sdk/client.go | ✅ | Test de polling |
| R-04 | Streaming SSE en tiempo real (`/config/stream`) | internal/server | ✅ | server_test.go |
| R-05 | Segmentación avanzada (9 operadores: eq, ne, gt, lt, gte, lte, contains, startsWith, in) | internal/rules/segrules.go | ✅ | evaluator_test.go |
| R-06 | Sticky bucketing determinista por flag (Salt) | internal/rules/evaluator.go | ✅ | Test de compatibilidad V1↔V2 |
| R-07 | EvaluateWithContext en SDK | internal/sdk/client.go | ✅ | sdk_integration_test.go |
| R-08 | Fallback automático SSE→polling | internal/sdk | ✅ | Test de fallback |
| R-09 | Dashboard A/B con HTML/CSS/JS inline | internal/metrics/handler.go | ✅ | handler_test.go |
| R-10 | Eventos de exposición y conversión | internal/metrics/store.go | ✅ | store_test.go |
| R-11 | Cálculo de uplift, p-value, significancia | internal/metrics | ✅ | Z-test tests |
| R-12 | Autenticación JWT multi-tenant | internal/auth/jwt.go | ✅ | jwt_test.go |
| R-13 | Audit log por mutación | internal/audit/audit.go | ✅ | audit_test.go |
| R-14 | WebSocket streaming (V5) | internal/ws, internal/server, internal/sdk | ✅ | go build + go vet + wscat manual |

---

## 🏗️ Marcos Conceptuales

### Evaluación local vs. remote evaluation
El insight arquitectónico: la evaluación del flag no necesita red. El servidor compila un "documento de configuración" con todas las reglas relevantes; el SDK lo descarga y evalúa localmente (hash determinista del ID de usuario + % de rollout). Si el servidor cae, el SDK sigue evaluando con la última config conocida. Esto da sub-milisegundo de latencia y tolerancia a fallos.

### Sticky bucketing
Para que un usuario siempre caiga en el mismo bucket (control/tratamiento) a lo largo de un experimento, el hash debe ser determinista y estable. La sal opcional por flag permite reasignar buckets sin romper V1 (back-compat implícita).

### Z-test para dos proporciones
El dashboard A/B usa un Z-test simplificado para comparar tasas de conversión control vs. tratamiento y reportar p-value + uplift relativo. Es una aproximación válida para muestras grandes (CLT).

---

## ✅ Justificación de Decisiones Técnicas

| Decisión | Opción elegida | Alternativas evaluadas | Razón |
|----------|---------------|----------------------|-------|
| Lenguaje | Go 1.22 | Rust, Java | Concurrencia suficiente con menor costo de desarrollo; el cuello real es distribución de config, no cómputo intensivo |
| Base de datos | SQLite (mattn/go-sqlite3) | Postgres, Redis, Memory-only | Single-file embebido; V1 usó memory, V3 persiste; Postgres solo cuando se necesite multi-instancia horizontal |
| Auth | golang-jwt/v5 | API key simple (V1) | Multi-tenant exige scopes y expiración; API key simple era insuficiente para aislamiento de inquilinos |
| Streaming | WebSocket (gorilla/websocket) + SSE (net/http stdlib) | long-polling | WebSocket aporta bidireccionalidad V5 (ping/pong heartbeat bidireccional + SDK reconnect con backoff exponencial 1s→30s); SSE se mantiene como fallback para proxies que bloquean WS; `Start()` del SDK cascadea ws → sse → polling transparentemente |
| Dashboard | HTML/CSS/JS inline | React SPA externa | Para MVP de métricas, inline evita build step; cuando se necesite interactividad compleja se extrae a SPA |
| Stats | Z-test manual | Librería estadística (gonum) | Una sola fórmula (dos proporciones) no justifica una dependencia; gonum se añadirá solo si se modelan más tests |

---

## 📦 Estado de Implementación

### Fases Completadas

| Fase | Descripción | Commit | Verificación |
|------|-------------|--------|--------------|
| V1 | CRUD + SDK evaluación local + polling + API key + tests | beaf494 | server_test.go, sdk_integration_test.go verde |
| V2 | SSE streaming + SegRules (9 ops) + sticky bucketing + EvaluateWithContext | beaf494 | Test compatibilidad V1↔V2 |
| V3 | Dashboard A/B + eventos + Z-test + API de métricas | beaf494 | handler_test.go, store_test.go |
| V3.1 | GitHub templates (issue/PR + CI 3-layer gates) | 19a692e | CI workflow |

### Próximos Pasos (Backlog)

| ID | Descripción | Prioridad | Issue |
|----|-------------|-----------|-------|
| B-1 | V5 — WebSocket streaming bidireccional | Alta | ✅ #1 — implementado en #1/60ae2f4 |
| B-2 | Autenticación avanzada (RBAC por tenant) | Media | #1 |
| B-3 | Multi-tenancy completo (isolación de datos) | Media | #1 |
| B-4 | SDKs multi-lenguaje (Python, JS) | Baja | — |
| B-5 | Segmentación avanzada con reglas por atributos anidados | Baja | — |

---

## ⚠️ Limitaciones Conocidas

1. Memory store fue el único store hasta V3 — SQLite recién añadido, aún sin migración de datos existentes en producción
2. Dashboard de métricas es estático (sin charts interactivos) — HTML/CSS/JS inline
3. No hay SDKs en otros lenguajes aún (solo Go)
4. SSE no funciona detrás de algunos proxies corporativos — fallback a polling cubre ese caso

---

## 🔐 Seguridad

- Autenticación JWT con expiración y scopes por rol
- API key con header `X-API-Key` (heredada de V1, retro-compatible)
- Audit log de cada mutación de flags (quién/cuándo/qué)
- SDKs funcionan offline si el servidor cae — no exponen config a través de red en evaluación

---

## 📚 Referencias

- [Feature Flags: Evaluación local vs. remota — Martin Fowler](https://martinfowler.com/articles/feature-toggles.html)
- [LaunchDarkly Streaming Architecture](https://launchdarkly.com/blog/introducing-s streaming/)
- [SSE spec — HTML Living Standard](https://html.spec.whatwg.org/multipage/server-sent-events.html)
- [Z-test para dos proporciones — StatTrek](https://www.statisticshowto.com/probability-and-statistics/hypothesis-testing/z-test/)

---

*Generado por SophIA — Sebastian Velasco's autonomous operating system*
