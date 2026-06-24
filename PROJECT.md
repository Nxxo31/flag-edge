# Flag Edge

## Status & Sprint
- **Status**: V3 Completado - Dashboard de métricas A/B básico con análisis estadístico
- **Sprint_goal**: Implementar V3 con dashboard web + endpoints de métricas + SDKs multi-lenguaje (placeholder)

## Problema
Los servicios de feature flags comerciales (LaunchDarkly) son costosos a escala y añaden latencia de red en cada evaluación de flag. Equipos con requisitos de baja latencia (ej. e-commerce, trading) no pueden depender de una llamada de red por cada decisión de flag.

## Mercado
Equipos de producto/ingeniería con necesidad de feature flags y experimentación A/B, especialmente con sensibilidad a latencia o costo.

## Valor profesional
Demuestra diseño de sistemas distribuidos de baja latencia, estrategias de propagación de configuración (push vs. pull), y SDKs cliente eficientes.

## Diferenciación
La evaluación del flag ocurre localmente en el SDK (sub-milisegundo, sin red) gracias a un modelo de configuración pre-compilada que se sincroniza en background — en vez del modelo típico de "preguntar al servidor en cada evaluación".

## Modelo de negocio
Servidor self-hosted open source; SaaS de pago con panel de experimentación, segmentación avanzada y análisis estadístico de A/B tests. **Sin tecnologías de pago en el stack**.

## Stack
- **Lenguaje:** Go (concurrencia suficiente con menor costo de desarrollo que Rust; el cuello de botella real es distribución de configuración, no cómputo intensivo).
- **Framework:** Servidor HTTP/SSE para streaming de actualizaciones de configuración a los SDKs.
- **Base de datos:** Memory store en MVP (SQLite/Postgres/Redis en V2-V3).
- **Cloud:** Agnóstico, contenedor único desplegable en cualquier proveedor.
- **APIs:** API de administración (CRUD de flags) + API de streaming de configuración para SDKs.
- **Observabilidad:** Métricas de evaluación de flags para análisis posterior.
- **Testing:** Tests de consistencia de reglas de segmentación ("sticky bucketing").
- **Seguridad:** Autenticación por SDK key con scopes (lectura de configuración vs. administración).

## Requisitos funcionales

### V1
- CRUD de feature flags con reglas de segmentación (on/off + rollout por porcentaje).
- SDK cliente que evalúa flags localmente sin llamada de red por evaluación.
- Sincronización en background de configuración actualizada (vía polling simple).

### V2 (Completado)
- Streaming en tiempo real vía SSE (`/config/stream`).
- Segmentación avanzada con reglas por atributos (SegRules: eq, ne, gt, lt, gte, lte, contains, startsWith, in).
- Sticky bucketing determinístico por flag (Salt opt-in, no breaking changes vs V1).
- EvaluateWithContext en SDK para pasar atributos de usuario.

### V3 (Actual - Completado)
- Dashboard web básico para métricas A/B (`/metrics/dashboard`).
- Endpoints para registrar eventos de exposición y conversión.
- Cálculo de resultados de experimento (uplift, p-value, significancia estadística).
- Análisis estadístico simplificado con Z-test para dos proporciones.
- API REST para métricas: summary, experiment, events.

## Requisitos no funcionales
- Evaluación de flag en el cliente: < 1ms, sin llamada de red.
- Prop v1: propagación de cambios en < 5s vía polling.
- Prop v2: propagación de cambios en tiempo real vía SSE.
- Disponibilidad del servicio de administración no debe afectar la evaluación de flags ya sincronizados (los SDKs siguen funcionando con la última configuración conocida si el servidor está caído).

## Arquitectura
El servidor central mantiene la fuente de verdad de las reglas. Los SDKs cliente descargan un "documento de configuración" compilado (todas las reglas necesarias para evaluar localmente) al iniciar, y se suscriben a un canal de actualizaciones (polling en MVP, SSE en V2) para refrescarlo en caliente. La evaluación de la regla (hash determinista del ID de usuario + porcentaje de rollout) ocurre completamente en el SDK, sin red.

## Lo completado en V3
✅ Dashboard web básico con HTML/CSS/JS inline (`/metrics/dashboard`)
✅ Endpoints para registrar eventos de exposición y conversión
✅ Cálculo de resultados de experimentos A/B (uplift relativo, p-value, significancia estadística)
✅ Z-test simplificado para dos proporciones
✅ Muestra de eventos recientes
✅ Tests de unidad para metrics store
✅ Proyecto compila y tests existentes siguen pasando

## Lo completado en V2
✅ Streaming en tiempo real vía SSE (`/config/stream`)
✅ Segmentación avanzada con SegRules (9 operadores)
✅ Sticky bucketing determinístico por flag (Salt)
✅ `EvaluateWithContext` en SDK
✅ Reglas de segmentación evaluadas en SDK (sin red)
✅ Fallback automático a polling si SSE no está disponible
✅ Tests de segmentación y compatibilidad V1
✅ Documentación actualizada para V2

## Lo completado en V1
✅ Servidor HTTP funcional con endpoints CRUD completos (GET, POST, PUT, DELETE)
✅ Autenticación por API key simple (X-API-Key header)
✅ SDK Go con polling y evaluación local sin red
✅ Endpoint /config para snapshots de configuración compilados
✅ Tests de unidad para reglas y almacenamiento
✅ Tests de integración server + SDK
✅ Documentación actualizada con quickstart y ejemplos

## Roadmap
- **V1:** ✅ CRUD básico + SDK con evaluación local + polling.
- **V2:** ✅ Streaming en tiempo real, segmentación avanzada, sticky bucketing.
- **V3:** ✅ Dashboard de métricas A/B, análisis estadístico básico, SDKs multi-lenguaje (placeholder).
- **V4:** 📋 Persistencia en DB, autenticación avanzada, multi-tenancy.

## Complejidad
Media-Alta (mitigada al limitarse al alcance definido).

## Tiempo estimado
2-3 semanas (MVP).

## Impacto GitHub
8/10

## Valor empleabilidad
8/10