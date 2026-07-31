# Flag Edge

[![CI](https://github.com/Nxxo31/flag-edge/actions/workflows/ci.yml/badge.svg)](https://github.com/Nxxo31/flag-edge/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

> Feature flag system self-hosted con evaluación local en el cliente para baja latencia.

Los servicios de feature flags comerciales (LaunchDarkly) son costosos a escala y añaden latencia de red en cada evaluación de flag. Flag Edge permite que la evaluación ocurra localmente en el SDK (sub-milisegundo) gracias a un modelo de configuración pre-compilada que se sincroniza en background.

---

## Arquitectura

```
┌────────────────────────────────────────────────────────────────────┐
│                         Flag Edge Server (Go)                       │
│                                                                     │
│  ┌─────────────────┐    ┌──────────────────────────────────────┐   │
│  │  HTTP API (mux) │───▶│              Store Layer              │   │
│  │                 │    │  ┌──────────┐    ┌────────────────┐  │   │
│  │  /health        │    │  │ Memory   │ or │ SQLite (WAL)    │  │   │
│  │  /flags (CRUD)  │    │  │ Store    │    │ + Migrations   │  │   │
│  │  /config        │    │  └──────────┘    └────────────────┘  │   │
│  │  /config/stream │    └──────────────────────────────────────┘   │
│  │  /evaluate      │                   │                            │
│  │  /metrics/*     │    ┌─────────────┴────────────────────────┐  │
│  │  /auth/token    │    │           Auth Layer                 │  │
│  │  /audit/*       │    │  API Key  ────▶  Mutations (POST/PUT) │  │
│  └────────┬────────┘    │  JWT (V4) ────▶  /audit, multi-tenant │  │
│           │             └──────────────────────────────────────┘  │
│           ▼                                                        │
│  ┌──────────────────────────────────────────────────────────────┐ │
│  │                    SSE Streaming                              │ │
│  │  /config/stream → push updates → SDK snapshot invalidation    │ │
│  └──────────────────────────────────────────────────────────────┘ │
└────────────────────────────────────────────────────────────────────┘
         ▲                                        │
         │ GET /config (poll) / SSE (stream)       │
         │                                        ▼
┌────────────────────────────────────────────────────────────────────┐
│                          SDK Client (Go)                           │
│  ┌───────────┐  ┌──────────────┐  ┌────────────────────────────┐ │
│  │  Local    │  │  Rules Engine │  │  Sticky Bucketing (FNV hash)│ │
│  │  Snapshot │─▶│  + Segmenting │  │  deterministic per-user     │ │
│  │  (in-mem) │  │  (no red)     │  │  rollout per flag salt     │ │
│  └───────────┘  └──────────────┘  └────────────────────────────┘ │
│  Evaluate: <1ms locally, no network call                           │
└────────────────────────────────────────────────────────────────────┘
```

---

## Versiones

### V4 (Actual) — Auth, Multi-tenancy & Persistence

- ✅ Autenticación JWT (`/auth/token`) con multi-tenancy
- ✅ Persistencia SQLite (modo WAL, migraciones embebidas)
- ✅ Audit log completo (quién cambió qué flag y cuándo)
- ✅ Endpoints de auditoría protegidos por JWT

### V3 — Metrics & Experimentation

- ✅ Dashboard HTML de métricas A/B (`/metrics/dashboard`)
- ✅ Eventos de exposición y conversión (`/metrics/events`)
- ✅ Resúmenes estadísticos (`/metrics/summary`)

### V2 — Streaming & Segmentación

- ✅ Streaming en tiempo real vía SSE (`/config/stream`)
- ✅ Segmentación avanzada con reglas por atributos (país, plan, etc.)
- ✅ Sticky bucketing determinístico por flag (Salt)
- ✅ `EvaluateWithContext` en SDK para pasar atributos de usuario
- ✅ Fallback automático a polling si SSE no está disponible

### V1 — Core

- Servidor con CRUD completo de flags (on/off + rollout por porcentaje)
- SDK cliente que evalúa flags localmente
- Sincronización mediante polling simple
- Autenticación por API key

---

## Empezando

### Requisitos

- Go 1.22+
- CGO habilitado (requerido por SQLite driver)

### Ejecutar localmente

```bash
# Clonar repositorio
git clone https://github.com/Nxxo31/flag-edge.git
cd flag-edge

# Compilar
go build -o flag-edge .

# Ejecutar con memoria (default)
./flag-edge

# Ejecutar con SQLite + JWT auth (V4)
./flag-edge -sqlite -jwt

# Especificar dirección
./flag-edge -addr=:8080
```

El servidor arrancará en `http://localhost:8080` y mostrará los endpoints disponibles.

### Flags de configuración

| Flag | Descripción | Default |
|------|-------------|---------|
| `-addr` | Dirección para escuchar | `localhost:8080` |
| `-sqlite` | Habilitar persistencia SQLite | `false` |
| `-jwt` | Habilitar autenticación JWT (V4) | `false` |
| `-db` | Ruta al archivo SQLite | `flagedge.db` |

### Variables de entorno

| Variable | Descripción | Default |
|----------|-------------|---------|
| `FLAGEDGE_API_KEY` | API key para autenticación en mutaciones | `dev-key-flag-edge-2026` |
| `ADDR` | Dirección para escuchar (sobrescribe flag `-addr`) | `localhost:8080` |

---

## API Reference

### Endpoints Públicos (sin auth)

| Método | Ruta | Descripción |
|--------|------|-------------|
| `GET` | `/health` | Health check |
| `GET` | `/flags` | Lista todos los flags |
| `GET` | `/flags/{key}` | Obtiene un flag específico |
| `GET` | `/config` | Snapshot compilado para SDKs |
| `GET` | `/config/stream` | Streaming SSE de cambios en tiempo real |
| `POST` | `/evaluate` | Evalúa un flag (server-side, para debugging) |

### Endpoints Privados (requieren `X-API-Key` header)

| Método | Ruta | Descripción |
|--------|------|-------------|
| `POST` | `/flags` | Crea un nuevo flag |
| `PUT` | `/flags/{key}` | Actualiza un flag existente |
| `DELETE` | `/flags/{key}` | Elimina un flag |

### Metrics (V3)

| Método | Ruta | Descripción |
|--------|------|-------------|
| `GET` | `/metrics/dashboard` | Dashboard HTML de métricas A/B |
| `POST` | `/metrics/events` | Registra evento de exposición/conversión |
| `GET` | `/metrics/summary` | Resúmenes estadísticos de todos los flags |

### Auth & Multi-tenancy (V4 — requiere SQLite + JWT)

| Método | Ruta | Descripción | Auth |
|--------|------|-------------|------|
| `POST` | `/auth/token` | Genera JWT (tenantId + apiKey) | API Key |
| `GET` | `/audit` | Log de auditoría completo | JWT |
| `GET` | `/audit/flags/{key}` | Log de auditoría para un flag específico | JWT |

---

## Uso del SDK (Go)

```go
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/Nxxo31/flag-edge/internal/sdk"
)

func main() {
	// Crear cliente apuntando al servidor
	client := sdk.NewClient("http://localhost:8080")

	// Configurar polling cada 10 segundos (opcional)
	client.SetPollInterval(10 * time.Second)

	// Iniciar polling en background con soporte SSE (fallback a polling)
	stopCh := client.StartPollingWithSSE()
	defer close(stopCh)

	// Esperar a que haya datos
	time.Sleep(1 * time.Second)

	// Evaluar flags - SIN LLAMADA DE RED
	enabled, err := client.Evaluate("user-123", "mi-flag")
	if err != nil {
		log.Fatalf("Error evaluando flag: %v", err)
	}
	fmt.Printf("Flag mi-flag para user-123: %v\n", enabled)

	// Evaluar con contexto (segmentación avanzada V2)
	result, err := client.EvaluateWithContext("user-123", "geo-feature", map[string]interface{}{
		"country": "US",
		"plan":    "premium",
	})
	if err != nil {
		log.Fatalf("Error: %v", err)
	}
	fmt.Printf("geo-feature: %v (%s)\n", result.Enabled, result.Reason)
}
```

---

## Segmentación Avanzada (V2)

Los flags ahora soportan reglas de segmentación basadas en atributos del usuario:

```json
{
  "key": "premium-feature",
  "enabled": true,
  "segRules": [
    {"field": "plan", "operator": "in", "value": ["premium", "enterprise"]},
    {"field": "country", "operator": "eq", "value": "US"}
  ],
  "segRulesMatch": "all"
}
```

**Operadores disponibles**: `eq`, `ne`, `gt`, `lt`, `gte`, `lte`, `contains`, `startsWith`, `in`

**Modos de match**:
- `all` (AND): el usuario debe cumplir todas las reglas
- `any` (OR): el usuario debe cumplir al menos una regla (default)

---

## Sticky Bucketing (V2)

Para garantizar consistencia determinística por flag, usar el campo `salt`:

```json
{
  "key": "my-experiment",
  "enabled": true,
  "rolloutPercentage": 50,
  "salt": "exp-2026-06"
}
```

Con `salt` configurado, el hash se calcula como `fnv(userID + flagKey + salt)`, garantizando que:
- El mismo usuario siempre recibe la misma variante para el mismo flag
- Cambiar el rollout no cambia las asignaciones existentes
- Diferentes flags pueden tener diferentes distribuciones

---

## Desarrollo

### Ejecutar tests

```bash
go test ./... -v
```

### Generar cobertura

```bash
go test ./... -coverprofile=coverage.out
go tool cover -html=coverage.out
```

---

## Licencia

MIT - ve el archivo [LICENSE](LICENSE) para más detalles.

---

## Roadmap

| Version | Estado | Features |
|---------|--------|----------|
| V1 | ✅ Completado | CRUD básico + SDK con polling + eval local |
| V2 | ✅ Completado | Streaming SSE, segmentación avanzada, sticky bucketing |
| V3 | ✅ Completado | Metrics dashboard, A/B testing, eventos de conversión |
| V4 | ✅ Completado | Auth JWT, multi-tenancy, SQLite persistence, audit log |
| V5 | 📋 Planeado | SDKs multi-lenguaje, panel de experimentación web, análisis Bayesiano |
