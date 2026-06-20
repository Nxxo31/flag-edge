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
│  │  Config   │  │                 │  │  Store       │   │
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

## MVP v1

- **Servidor**: CRUD completo de flags (on/off + rollout por porcentaje)
- **SDK Cliente**: Evalúa flags localmente, sincroniza mediante polling simple
- **Almacenamiento**: En memoria (para producción usar SQLite/Postgres/Redis)
- **Autenticación**: API key para endpoints de administración (mutaciones)
- **Público**: Endpoints de lectura para SDKs (`/flags`, `/config`, `/health`)

## Empezando

### Requisitos

- Go 1.22+

### Ejecutar localmente

```bash
# Clonar repositorio
git clone https://github.com/tu-usuario/flag-edge.git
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

	"github.com/tu-usuario/flag-edge/internal/sdk"
)

func main() {
	// Crear cliente apuntando al servidor
	client := sdk.NewClient("http://localhost:8080")

	// Configurar polling cada 10 segundos (opcional)
	client.SetPollInterval(10 * time.Second)

	// Iniciar polling en background
	stopCh := client.StartPolling()
	defer close(stopCh)

	// Esperar a que haya datos (opcional, para demo)
	time.Sleep(1 * time.Second)

	// Evaluar flags - SIN LLAMADA DE RED
	enabled, err := client.Evaluate("user-123", "mi-flag")
	if err != nil {
		log.Fatalf("Error evaluando flag: %v", err)
	}
	fmt.Printf("Flag mi-flag para user-123: %v\n", enabled)
}
```

### Uso del SDK (JavaScript - ejemplo básico)

```javascript
class FlagEdgeClient {
  constructor(baseUrl, pollInterval = 5000) {
    this.baseUrl = baseUrl.endsWith('/') ? baseUrl.slice(0, -1) : baseUrl;
    this.pollInterval = pollInterval;
    this.flags = new Map();
    this.pollTimer = null;
  }

  async poll() {
    try {
      const response = await fetch(`${this.baseUrl}/config`);
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      const snapshot = await response.json();
      this.flags.clear();
      for (const flag of snapshot.flags) {
        this.flags.set(flag.key, flag);
      }
    } catch (error) {
      console.warn("Flag polling failed:", error);
    }
  }

  startPolling() {
    this.poll(); // primera llamada inmediata
    this.pollTimer = setInterval(() => this.poll(), this.pollInterval);
  }

  stopPolling() {
    if (this.pollTimer) {
      clearInterval(this.pollTimer);
      this.pollTimer = null;
    }
  }

  evaluate(userId, flagKey) {
    const flag = this.flags.get(flagKey);
    if (!flag) {
      throw new Error(`Flag ${flagKey} not found in local snapshot`);
    }

    // Algoritmo de evaluación idéntico al del servidor (FNV hash)
    if (!flag.enabled) return { enabled: false, reason: "flag_disabled" };
    if (flag.rolloutPercentage === 100) return { enabled: true, reason: "always_on" };
    if (flag.rolloutPercentage === 0) return { enabled: false, reason: "rollout_zero" };

    // FNV-1a hash
    let hash = 0x811c9dc5;
    for (let i = 0; i < userId.length; i++) {
      hash ^= userId.charCodeAt(i);
      hash += (hash << 1) + (hash << 4) + (hash << 7) + (hash << 8) + (hash << 24);
      hash >>>= 0; // Convert to unsigned 32-bit
    }
    const bucket = Math.abs(hash) % 100;
    return {
      enabled: bucket < flag.rolloutPercentage,
      reason: "rollout"
    };
  }
}

// Uso
const client = new FlagEdgeClient("http://localhost:8080");
client.startPolling();

// Esperar a que se complete el primer poll (en producción usar callbacks/Promises)
setTimeout(() => {
  try {
    const result = client.evaluate("user-123", "mi-flag");
    console.log(`Flag mi-flag: ${result.enabled} (${result.reason})`);
  } catch (error) {
    console.error(error);
  }
}, 100);
```

## API Reference

### Endpoints Públicos (sin auth)

| Método | Ruta | Descripción |
|--------|------|-------------|
| GET | `/health` | Health check |
| GET | `/flags` | Lista todos los flags |
| GET | `/flags/{key}` | Obtiene un flag específico |
| GET | `/config` | **Para SDKs**: snapshot compilado de todos los flags |

### Endpoints Privados (requieren `X-API-Key` header)

| Método | Ruta | Descripción |
|--------|------|-------------|
| POST | `/flags` | Crea un nuevo flag |
| PUT | `/flags/{key}` | Actualiza un flag existente |
| DELETE | `/flags/{key}` | Elimina un flag |
| POST | `/evaluate` | Evalúa un flag (server-side, para debugging) |

### Modelo de Flag

```json
{
  "key": "string",
  "enabled": true,
  "rolloutPercentage": 80,
  "updatedAt": "2026-06-20T13:53:00Z"
}
```

- `key`: identificador único del flag
- `enabled`: si el flag está activo (si es false, siempre retorna disabled)
- `rolloutPercentage`: porcentaje de usuarios que reciben el flag (0-100)

### Modelo de ConfigSnapshot (para SDKs)

```json
{
  "flags": [ /* array de Flag objects */ ],
  "generated": "2026-06-20T13:53:00Z"
}
```

### Modelo de EvaluationRequest

```json
{
  "userId": "string",
  "flagKey": "string"
}
```

### Modelo de EvaluationResult

```json
{
  "enabled": true,
  "reason": "always_on|rollout|flag_disabled|rollout_zero"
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
- **V2**: 🚧 Streaming en tiempo real (SSE/WebSocket), segmentación avanzada, sticky bucketing
- **V3**: 📋 SaaS con panel de experimentación, análisis estadístico A/B, SDKs multi-lenguaje

---