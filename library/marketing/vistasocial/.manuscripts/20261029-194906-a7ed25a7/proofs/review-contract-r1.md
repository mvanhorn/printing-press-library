# Phase 17 — ronda 1 — mantenibilidad y contrato API/MCP

Revisión de solo lectura del árbol impreso. No se modificó código ni documentación. Pruebas con credenciales ficticias, directorios temporales y transporte de memoria; cero llamadas HTTP externas y cero escrituras a cuentas. Fecha: 2026-10-29 (America/Monterrey).

## Hallazgos de integración propios

### C1 · P2 · SQL MCP abre una base distinta de la que llena sync

- Ubicación: `internal/cli/vista_scope.go:14-31`, `internal/cli/vista_local.go:44`; consumidor `internal/mcp/tools.go:579` / `internal/cli/helpers.go:4284`.
- El adaptador unifica las rutas por un `PersistentPreRunE` de Cobra, pero el handler SQL MCP se ejecuta dentro del servidor, sin ese pre-run. Además `MCPStorePath()` vuelve a ejecutar la función genérica que sólo considera la identidad REST del framework. Por eso ignora la ruta usada por `vistaDefaultDBPath()` tanto con OAuth como con REST.
- Reproducido por overlay, sin editar el árbol fuente: `TestReviewContractMCPPathMatchesScopedMirror` falla en ambos modos. OAuth: MCP abre `data.db`, mientras snapshot/sync escribe `data-oauth-00000000000000000000000000000001.db`. REST: MCP abre `data-6334e65c2219.db`, mientras snapshot/sync escribe `data-rest-6334e65c221955cfcac66e23cc9522ec.db` (hash de una credencial de prueba, no real).
- Impacto: después de un sync correcto, el tool SQL responde que no hay mirror o consulta un mirror anterior distinto. La afirmación “Run sync first” no repara el problema. En particular OAuth podría leer el viejo `data.db` de un contexto anterior si existe.
- Fix sugerido: un resolver de ruta compartido por CLI y MCP que consulte `vistaDefaultDBPath`/ScopeKey, registrado mediante una extensión durable; evitar parchear directamente `helpers.go` generado. Verificar mismo path real tras sync en OAuth y REST, además de aislamiento entre dos sesiones.

### C2 · P2 · Los checks de thumbnails desaparecen cuando hay una clave REST

- Ubicación: `internal/cli/vista_client.go:23-24`; `internal/vista/transport.go:28-29`. Los comandos tipados, por ejemplo `internal/cli/media_create.go:111`, despachan al cliente sin llamar al validador.
- `ValidateThumbnailInput` sólo se ejecuta desde `api call` o dentro del transporte OAuth. El hook no instala ese transporte cuando existe REST; así los comandos tipados y el dispatcher MCP dejan pasar las combinaciones que la otra ruta rechaza: URL más offset, URL local, o thumbnail con `customization.video_processing=false`.
- Reproducido por `TestReviewContractRESTThumbnailValidation`: el mismo objeto `{type:video,thumbnail_url:https://assets.example.com/cover.jpg,thumb_offset:0}` falla `vista.ValidateInput` y, después de `ApplyClientHooks`, alcanza una vez el RoundTripper de memoria de REST y devuelve éxito. No hubo conexión de red.
- Impacto: cambiar de OAuth a la clave REST altera la semántica de validación y permite enviar una petición que tiene dos elecciones incompatibles de thumbnail; el servidor puede rechazarla o aplicar una precedencia no elegida por el usuario.
- Fix sugerido: separar validación del adaptador de transporte, ejecutarla antes de escoger REST/MCP mediante un hook durable común. Conservar exactamente los offsets explícitos de cero y los URLs originales válidos.

### C3 · P2 · --timeout explícito no controla las solicitudes de login OAuth

- Ubicación: `internal/cli/vista_auth.go:182`, `:188`.
- El comando ignora `flags.timeout`: fija `TokenTimeout:25s` y llama `vista.Login(cmd.Context(), opts)`. `internal/vista/auth.go:368` y `:448` usan ese timeout fijo para registro y token exchange. Ejemplo: `auth login --timeout 100ms` puede dejar cada una de esas solicitudes activa hasta 25s.
- Evidencia estática; no se ejecutó login ni registro ni token exchange durante esta revisión. Es el incumplimiento concreto del check Phase17 para paquetes hermanos, no un reclamo de que el tiempo de interacción de navegador deba ser un minuto.
- Fix sugerido: aplicar el timeout explícito a las fases de red de OAuth, por ejemplo `TokenTimeout=min(25s, flags.timeout)` cuando haya límite positivo/expreso; mantener `--callback-timeout` como el límite independiente de la espera del navegador. No envolver todo Login en el timeout por defecto y recortar accidentalmente los cinco minutos del callback.

## Retro separado — superficies generadas

### R1 · P2 · Context MCP anuncia clave API obligatoria aunque OAuth funciona

- Ubicación impresa: `internal/mcp/tools.go:989-1000`. La entrada `auth.type=api_key` y `VISTA_SOCIAL_API_KEY.required=true` contradice el flujo OAuth del build y el `agent-context` corregido en `vista_auth.go`.
- Repro de solo lectura: el handler `context` serializa ese literal sin consultar el hook OAuth. Un host que use este contexto para configurar el servidor pedirá una clave REST innecesaria y posiblemente un cambio de plan, aunque `vistasocial_read` ya funciona con OAuth.
- Origen: `internal/generator/templates/mcp_tools.go.tmpl:1990-2010` de Printing Press v4.33.8 imprime únicamente `.Auth`/sus EnvVars y no tiene el override de contexto usado por el adaptador de CLI. La misma superficie dice endpoint tools tipados (`tools.go:983`) aunque el build usa las herramientas de orquestación.
- Se registra como candidato de metadata generada; no se parcheó `tools.go`. Resolver desde fuente de configuración/generación o una extensión explícita de metadata MCP, no en el literal impreso.

## Verificación y límites

- `GOTOOLCHAIN=go1.26.10 go test ./internal/vista ./internal/mcp ./internal/cli -run 'Test(Thumbnail|InvalidThumbnail|Vista|MCPContext|MCPRegister)' -count=1` pasó: vista, mcp, cli.
- Catalog vs registry: 93 operaciones POST; 45 reads y 48 writes; `NeedsConfirm` concuerda con el catálogo en las 93 rutas. No se encontró una clasificación de escritura como lectura.
- Pruebas existentes de thumbnail conservan URL personalizada, offset cero y `video_processing=true` en el tools/call mock.
- Las dos pruebas overlay nuevas fallan deliberadamente para exponer C1 y C2. Fuentes y overlay están fuera del árbol del CLI en `review-work/contract-r1/`; comando: `GOTOOLCHAIN=go1.26.10 go test -overlay=<RUN>/review-work/contract-r1/overlay.json ./internal/cli -run '^TestReviewContract' -count=1 -v`.
- No se vio una falta de boundCtx en remote tools/call, api call, sync o snapshot capture. NewRuntime sólo carga archivos; el refresh ocurre dentro del contexto de Call.
- No se encontraron hallazgos adicionales concretos de mantenibilidad que justificaran un refactor. No se cambió ningún paquete reservado ni se creó publicación git.
