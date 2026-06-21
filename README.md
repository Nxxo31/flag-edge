# Flag Edge

> Feature flag system self-hosted con evaluación local en el cliente para baja latencia.

Los servicios de feature flags comerciales (LaunchDarkly) son costosos a escala y añaden latencia de red en cada evaluación de flag. Flag Edge permite que la evaluación ocurra localmente en el SDK (sub-milisegundo) gracias a un modelo de configuración pre-compilada que se sincroniza en background.

## Arquitectura

```
┌─────────────────┐     polling     ┌─────────────────────┐
│   Application   │◄────────────────┤   flag-edge Server  │
│   (SDK)         │                 │   (Go HTTP API)     │
│                 │                 │                     │
│  ┌───────────┐  │                 │  ┌──────────────┐   │
│  │  Local    │◄─┤  /config        │  │  Memory      │   │
│  │  Config   │  │  /config/stream │  │  Store       │   │
│  │  Snapshot │  │                 │  │              │   │
│  └─────┬─────┘  │                 │  │  ┌────────┐  │   │
│        │        │                 │  │  │ Rules  │  │   │
│        ▼        │                 │  │  │Engine  │  │   │
│  ┌───────────┐  │                 │  │  └───┬────┘  │   │
│  │ Evaluate  │  │                 │  │      │       │   │
│  │  < 1ms    │  │                 │  │  ┌───▼────┐  │   │
│  │  (no red) │  │                 │  │  │ CRUD   │  │   │
│  └───────────┘  │                 │  │  │ API    │  │   │
│                 │                 │  │  └───┬────┘  │   │
└─────────────────┘                 │  │  ┌───▼───┐  │   │
                                    │  │  │/health│  │   │
                                    │  │  │/flags │  │   │
                                    │  │  │/config│  │   │
                                    │  │  │/evaluate│ │   │
                                    └──┴──┴───────┴──┘   │
```

## Versiones

### V2 (Actual)
- ✅ Streaming en tiempo real vía SSE (`/config/stream`)
- ✅ Segmentación avanzada con reglas por atributos (país, plan, etc.)
- ✅ Sticky bucketing determinístico por flag (Salt)
- ✅ `EvaluateWithContext` en SDK para pasar atributos de usuario
- ✅ Fallback automático a polling si SSE no está disponible

### V1 (Completado)
- Servidor con CRUD completo de flags (on/off + rollout por porcentaje)
- SDK cliente que evalúa flags localmente
- Sincronización mediante polling simple
- Autenticación por API key

## Empezando

### Requisitos

- Go 1.22+

### Ejecutar localmente

```bash
# Clonar repositorio
git clone https://github.com/Nxxo31/flag-edge.git
cd flag-edge

# Compilar
go build -o flag-edge .

# Ejecutar (usa API key por defecto en dev)
./flag-edge
# o especificar dirección
./flag-edge -addr=:8080
```

El servidor arrancará en `http://localhost:8080` y mostrará los endpoints disponibles.

### Variables de entorno

| Variable | Descripción | Default |
|----------|-------------|---------|
| `FLAGEDGE_API_KEY` | API key para autenticación en mutaciones (POST/PUT/DELETE) | `dev-key-flag-edge-2026` |
| `ADDR` | Dirección para escuchar (sobrescribe flag `-addr`) | `localhost:8080` |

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

## API Reference

### Endpoints Públicos (sin auth)

| Método | Ruta | Descripción |
|--------|------|-------------|
| GET | `/health` | Health check |
| GET | `/flags` | Lista todos los flags |
| GET | `/flags/{key}` | Obtiene un flag específico |
| GET | `/config` | Snapshot compilado para SDKs |
| GET | `/config/stream` | Streaming SSE de cambios en tiempo real |

### Endpoints Privados (requieren `X-API-Key` header)

| Método | Ruta | Descripción |
|--------|------|-------------|
| POST | `/flags` | Crea un nuevo flag |
| PUT | `/flags/{key}` | Actualiza un flag existente |
| DELETE | `/flags/{key}` | Elimina un flag |
| POST | `/evaluate` | Evalúa un flag (server-side, para debugging) |

### Modelo de Flag (V2)

```json
{
  "key": "string",
  "enabled": true,
  "rolloutPercentage": 80,
  "segRules": [
    {"field": "country", "operator": "eq", "value": "US"}
  ],
  "segRulesMatch": "all",
  "salt": "my-experiment-salt",
  "updatedAt": "2026-06-20T13:53:00Z"
}
```

### Modelo de EvaluationRequest (V2)

```json
{
  "userId": "string",
  "flagKey": "string",
  "context": {
    "country": "US",
    "plan": "premium"
  }
}
```

### Modelo de EvaluationResult

```json
{
  "enabled": true,
  "reason": "targeted|always_on|rollout|flag_disabled|rollout_zero"
}
```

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

## Licencia

MIT - ve el archivo [LICENSE](LICENSE) para más detalles.

## Roadmap

- **V1**: ✅ CRUD básico + SDK con polling + eval local
- **V2**: ✅ Streaming en tiempo real (SSE), segmentación avanzada, sticky bucketing
- **V3**: 📋 SaaS con panel de experimentación, análisis estadístico A/B, SDKs multi-lenguaje

---