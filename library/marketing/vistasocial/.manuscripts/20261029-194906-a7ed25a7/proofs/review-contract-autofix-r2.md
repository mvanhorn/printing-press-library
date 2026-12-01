# Phase17 — autofix ronda2 — MCP metadata

Mitigados R2-1 (`vistasocial_get` inútil para los93POST) y R2-2 (context auth/tool surface incorrectos). Se conserva el reporte `review-contract-r2.md` y el origen de máquina. No se ejecutó ningún endpoint ni se hizo HTTP a Vista Social ni se modificaron cuentas.

## Archivos

- Nuevo preservado `internal/mcp/vista_metadata.go`: metadata de endpoints y override provider-specific del contexto, sin cargar credenciales ni construir clientes. `vistaEndpointMetadataResult` incluye input_schema oficial, lista de campos, required_fields, read_only, execution_requires_confirmation y el dispatcher de ejecución correspondiente. La respuesta declara metadata_only=true. Obtener metadata de una escritura no ejecuta ni autoriza esa escritura.
- Nuevo preservado `internal/mcp/vista_metadata_test.go`: prueba los93 IDs y schemas (incluye me.me y posts.save), contador de transporte que exige cero HTTP, campos de post/thumbnail, OAuth primario/REST opcional, tool_count real y ausencia de exposición de una clave ficticia en context.
- `internal/mcp/code_orch.go`: puntos de enlace mínimos a descripciones preservadas y al helper de metadata en lugar del rechazo GET-only. Comentario de cabecera alineado.
- `internal/mcp/tools.go`: única adaptación funcional `return toolResultJSON(vistaContextMetadata(ctx))` al final del handler de contexto. No se reemplazó el gran literal generado.

## Ledger de adaptaciones generadas

1. `code_orch.go::RegisterCodeOrchestrationTools`, bloque vistasocial_get: usar `vistaGetToolDescription` y `vistaGetEndpointDescription`. El texto explica que cualquier método documentado puede consultarse y que esta acción nunca ejecuta el endpoint.
2. `code_orch.go::handleCodeOrchGet`: conservar validación de endpoint_id y búsqueda del registro; reemplazar el gate GET y serialización antigua por `return vistaEndpointMetadataResult(ep)`.
3. `tools.go::handleContextResult`: envolver `ctx` con `vistaContextMetadata(ctx)` al serializar.
4. Comentario inicial de code_orch.go: metadata “for one documented endpoint”, coherente con todos los métodos.

Origen de máquina conservado: v4.33.8 `internal/generator/templates/mcp_code_orch.go.tmpl:382-394` y `internal/generator/templates/mcp_tools.go.tmpl` bloques tool_surface/auth/query_tips. Se aplicó mitigación local explícita por consolidación R2; los retro siguen siendo válidos hasta corregir la generación. Una regeneración debe reponer estos pequeños puntos de enlace o adoptar un hook equivalente.

## Verificación

- PASS `GOTOOLCHAIN=go1.26.10 go test ./internal/mcp -run 'Test(VistaGet|VistaMCPContext|MCPContext|MCPRegister)' -count=1`.
- PASS `GOTOOLCHAIN=go1.26.10 go test -race ./internal/mcp -count=1`.
- PASS `GOTOOLCHAIN=go1.26.10 go build ./...`.
- Las93 consultas de metadata mantienen los schemas completos por debajo del presupuesto MCP y retornan éxito sin crear un cliente de API. La metadata del endpoint write sigue marcando execution_requires_confirmation=true y apunta a vistasocial_execute, sin tocar su handler o política de confirmación.
