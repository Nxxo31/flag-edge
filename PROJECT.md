# Flag Edge

## Status & Sprint
- **Status**: MVP V1 Completo - Implementación funcional de servidor, SDK y tests
- **Sprint goal**: Implementar MVP V1 con CRUD básico, SDK con evaluación local y polling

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

## Stack recomendado
- **Lenguaje:** Go (concurrencia suficiente con menor costo de desarrollo que Rust; el cuello de botella real es distribución de configuración, no cómputo intensivo). Sin costo.
- **Framework:** Servidor HTTP/SSE para streaming de actualizaciones de configuración a los SDKs. Sin costo.
- **Base de datos:** Postgres para definiciones de flags/reglas; Redis para distribución de actualizaciones en tiempo real (pub/sub). Sin costo en MVP (SQLite como alternativa para self-hosted).
- **Cloud:** Agnóstico, contenedor único desplegable en cualquier proveedor. Sin costo en MVP.
- **APIs:** API de administración (CRUD de flags) + API de streaming de configuración para SDKs. Sin costo.
- **Infraestructura:** CDN/edge cache opcional para servir configuración estática globalmente con baja latencia. Sin costo en MVP.
- **Observabilidad:** Métricas de evaluación de flags (qué variante recibió cada usuario) para análisis posterior. Sin costo.
- **Testing:** Tests de consistencia de reglas de segmentación (mismo usuario siempre recibe la misma variante — "sticky bucketing"). Sin costo.
- **Seguridad:** Autenticación por SDK key with scopes (lectura de configuración vs. administración).

## Requisitos funcionales (alcance MVP)
- CRUD de feature flags con reglas de segmentación (on/off + rollout por porcentaje en el MVP).
- SDK cliente que evalúa flags localmente sin llamada de red por evaluación.
- Sincronización en background de configuración actualizada (vía polling simple en el MVP).
- Registro de eventos de evaluación para análisis de experimentos A/B (diferido a V2 si es necesario para el MVP).

## Requisitos no funcionales
- Evaluación de flag en el cliente: < 1ms, sin llamada de red.
- Propagación de cambios de configuración a todos los SDKs activos en menos de 5 segundos (en el MVP, vía polling; streaming en tiempo real queda para V2).
- Disponibilidad del servicio de administración no debe afectar la evaluación de flags ya sincronizados (los SDKs siguen funcionando con la última configuración conocida si el servidor está caído).

## Arquitectura
El servidor central mantiene la fuente de verdad de las reglas. Los SDKs cliente descargan un "documento de configuración" compilado (todas las reglas necesarias para evaluar localmente) al iniciar, y se suscriben a un canal de actualizaciones (polling en MVP, SSE/WebSocket en V2) para refrescarlo en caliente. La evaluación de la regla (hash determinista del ID de usuario + porcentaje de rollout) ocurre completamente en el SDK, sin red.

## MVP
Servidor con CRUD básico de flags (on/off + rollout por porcentaje), SDK JS que evalúa localmente con sincronización por polling simple.

## Lo completado en este sprint
✅ Servidor HTTP funcional con endpoints CRUD completos (GET, POST, PUT, DELETE)
✅ Autenticación por API key simple (X-API-Key header)
✅ SDK Go con polling y evaluación local sin red
✅ Endpoint /config para snapshots de configuración compilados
✅ Tests de unidad para reglas y almacenamiento
✅ Tests de integración server + SDK
✅ Makefile con comandos de build, test y run
✅ Documentación actualizada con quickstart y ejemplos

## Roadmap
- **V1:** CRUD básico + SDK con evaluación local + polling.
- **V2:** Streaming en tiempo real, segmentación avanzada, sticky bucketing.
- **V3:** SaaS con análisis estadístico de experimentos A/B, SDKs multi-lenguaje.

## Complejidad
Media-Alta (mitigada al limitarse al alcance MVP).

## Tiempo estimado
2-3 semanas (MVP).

## Impacto GitHub
7/10

## Valor empleabilidad
8/10