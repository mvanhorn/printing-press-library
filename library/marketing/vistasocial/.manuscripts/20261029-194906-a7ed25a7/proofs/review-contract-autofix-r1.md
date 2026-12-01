# Phase 17 — autofix ronda 1 — contrato y SQLite

Se conservó `review-contract-r1.md` como el registro original de findings. C1 quedó mitigado en esta ronda; C2/C3 tienen otros responsables. La vulnerabilidad de DSN consolidada por el reviewer de seguridad quedó mitigada aquí. Sin HTTP ni cambios a cuentas o datos del usuario; pruebas sólo en directorios temporales.

## Parches y durabilidad

- `internal/cli/helpers.go`, función `MCPStorePath`: reemplazo mínimo del resolver genérico por `return vistaDefaultDBPath("")`. El algoritmo de scope permanece en el archivo preservado `vista_local.go`, compartido con sync/snapshot/search/query.
- `internal/cli/vista_mcp_path_test.go`: prueba preservada de lectura del mismo archivo real tras escribir un mirror temporal con OAuth y REST; también confirma que una nueva sesión OAuth elige otra ruta.
- `internal/mcp/tools_test.go`: aserción mínima actualizada para que crear un `data.db` legado no desplace el mirror scoped actual.
- `internal/store/vista_readonly.go`: nuevo helper preservado `vistaReadOnlySQLiteDSN(path,busyTimeoutMillis)`. Convierte el path literal a absoluto y a URL `file:` mediante `net/url`; las opciones se agregan como query estructurada. Esto escapa `?`, `#`, espacios y `%`. Fija `mode=ro` y agrega `_pragma=query_only(ON)` como defensa adicional, conservando timeout/pragmas del lector.
- `internal/store/store.go`: dos adaptaciones mínimas a código generado: `OpenReadOnlyContext` construye DSN con helper + busy_timeout5000 y la prueba de versión `rejectNewerSchemaBeforeJournalMode` usa el mismo helper + busy_timeout1000. El fallback immutable conserva la query segura ya construida.
- `internal/store/vista_readonly_test.go`: pruebas preservadas de archivos normales/especiales, paths relativos, lecturas correctas, bloqueo de INSERT y WITH…INSERT, y bloqueo persistente por mode=ro incluso tras desactivar query_only. También prueba el ataque exacto `existing.db?mode=rw&ignored=` cuando sólo existe `existing.db`: ahora falla al abrir el path literal en vez de retargetear el archivo base. La preflight reconoce el user_version del nombre especial real.

## Ledger de parches generados (reaplicar/verificar al regenerar)

1. `internal/cli/helpers.go::MCPStorePath`: cuerpo `return vistaDefaultDBPath("")`. Origen genérico: `internal/generator/templates/helpers.go.tmpl::MCPStorePath` en v4.33.8. Integración específica necesaria porque el resolver por hooks Cobra no corre dentro de SQL MCP. Mantener este punto de enlace hasta que exista un hook de resolver de store compartido CLI/MCP.
2. `internal/mcp/tools_test.go::TestMCPDBPathUsesCredentialScopedStore`: después de crear `data.db`, seguir esperando `wantCLI`, sin adopción del legado. La prueba preservada adicional cubre el contrato Vista real.
3. `internal/store/store.go::OpenReadOnlyContext`: `dsn, err := vistaReadOnlySQLiteDSN(dbPath, 5000)` y retorno de error al resolver. Origen vulnerable: `internal/generator/templates/store.go.tmpl:154` v4.33.8.
4. `internal/store/store.go::rejectNewerSchemaBeforeJournalMode`: `dsn, err := vistaReadOnlySQLiteDSN(dbPath, 1000)` y `sql.Open("sqlite", dsn)`. Origen vulnerable: `internal/generator/templates/store.go.tmpl:268` v4.33.8.

Los dos últimos siguen siendo bugs de máquina y requieren retro: concatenar un filesystem path dentro de una URI SQLite deja inyectar query options y redirige el archivo abierto. Se mitigaron localmente por instrucción de consolidación; no se ocultó su origen ni se tocaron cliutil/cobratree. R1 metadata MCP del reporte original permanece como retro separado.

## Validación

- PASS: `GOTOOLCHAIN=go1.26.10 go test ./internal/store ./internal/cli ./internal/mcp -run 'Test(VistaReadOnly|VistaMCPStore|MCPDBPath|MCPPathResolution|OpenReadOnly|OpenAppliesPragmas)' -count=1`.
- PASS: `GOTOOLCHAIN=go1.26.10 go test -race ./internal/store ./internal/cli ./internal/mcp -count=1` (store14.010s, cli17.294s, mcp3.222s).
- PASS: `GOTOOLCHAIN=go1.26.10 go build ./...`.
- PASS adicional tras agregar el repro exacto de sufijo URI: `GOTOOLCHAIN=go1.26.10 go test -race ./internal/store -run '^TestVistaReadOnly' -count=1`.

Límite: el DSN de apertura **de escritura** del generador aún acepta un path con query sin escapar. Ese comportamiento no forma parte de la ruta read-only ni permite que la nueva ruta read-only escriba; las fixtures de nombres especiales se crearon con un DSN seguro explícito. Conviene incluir el constructor de DSN de escritura en el retro general para que toda ruta de filesystem reciba el mismo tratamiento al generar.
