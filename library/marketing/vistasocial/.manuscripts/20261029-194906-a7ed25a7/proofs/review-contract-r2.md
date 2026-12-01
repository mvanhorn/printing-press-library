# Phase 17 — ronda 2 — mantenibilidad y contrato API/MCP

Revisión completa del scope original: CLI, client, store, MCP excluyendo cobratree, cmd, vista, ops y snapshots. Sólo lectura en esta ronda; sin HTTP externo, cuentas ni cambios de fuentes. Se revisaron los cambios consolidados de R1 y las rutas que no cambiaron. Los hallazgos propios C1-C3 de R1 están mitigados: rutas MCP/CLI compartidas, validación RequestGuard REST/OAuth y límites separados de red/callback OAuth.

## Resultado de código propio

Sin hallazgos adicionales concretos en la extensión propia. La clasificación de las93 operaciones sigue siendo45 lecturas/48 escrituras, y la protección de los48 comandos tipados se registra desde una extensión preservada. RequestGuard valida antes de despachar tanto REST como OAuth y rechaza mutaciones en cualquier harness. El offset explícito de cero se conserva. El parser de `api call` y el transporte/guard usan json.Number. Los lectores SQLite comparten rutas y construyen URLs escapados; la versión preflight también usa el helper. No se encontró nueva divergencia de contrato en los entrypoints cmd ni un nuevo refactor obligatorio.

## Retro / código generado — hallazgos concretos pendientes

### R2-1 · P2 · vistasocial_get no acepta ningún endpoint del catálogo

- Ubicación: `internal/mcp/code_orch.go:1527-1528`; la herramienta se registra en el mismo archivo al inicio.
- El handler exige `ep.Method == GET`, mientras todos los93 endpoints de este build son POST. Así el tool de metadata no tiene un solo argumento endpoint_id que pueda devolver éxito. No llama al API; la restricción de verbo tampoco aporta seguridad a una consulta del registro local.
- Repro confirmado con overlay de sólo prueba: `TestReviewContractMetadataToolHasAUsableEndpoint` recorre los93 IDs con `handleCodeOrchGet` y obtiene cero éxitos. No se construye cliente ni se hace red.
- Origen: `internal/generator/templates/mcp_code_orch.go.tmpl:382-394`, Printing Press v4.33.8. El template conserva el límite GET aunque el read dispatcher ya soporta POST de lectura.
- Fix sugerido: hacer lookup de metadata de cualquier endpoint declarado, incluir schema/campos/effect del catálogo y adaptar la descripción registrada para no anunciar exclusivamente GET. Se puede delegar desde el handler generado a un helper preservado con un punto de enlace mínimo y ledger, sin cambiar la política de ejecución.

### R2-2 · P2 · El contexto MCP sigue exigiendo API key y describe herramientas inexistentes

- Ubicación: `internal/mcp/tools.go:983`, `:989-1000`.
- `context` dice `auth.type=api_key`, `VISTA_SOCIAL_API_KEY.required=true` y “Endpoint tools keep typed schemas”. El servidor de este build opera con OAuth sin REST y registra orquestación más mirrors; las herramientas por endpoint están suprimidas. Un cliente que configure el servidor desde ese contexto recibe instrucciones erróneas.
- Evidencia: literal serializado por el handler sin un override OAuth; coincide con R1-R1. El `agent-context` del CLI sí tiene override propio y la divergencia sigue siendo visible.
- Origen: `internal/generator/templates/mcp_tools.go.tmpl:1990-2010` y el bloque `tool_surface`, v4.33.8. Resolver mediante metadata preservada/callsite mínimo más ledger, o mediante la fuente de generación; no considerar arreglado sólo por el README.

### R2-3 · P2 · --stdin de los comandos generados redondea IDs antes del guard

- Ubicación representativa: `internal/cli/users_delete.go:68`; también `posts_save.go:176`. Se encontraron84 ocurrencias del mismo patrón `json.Unmarshal(stdinData, &jsonBody)`.
- El parser de `api call` ya conserva precisión, pero los comandos generados decodifican stdin a `map[string]any` con float64. RequestGuard recibe el cuerpo ya redondeado y no puede recuperar el número original.
- Repro confirmado, sólo dry-run: con `{user_id:9007199254740993,profile_group_ids:["101"]}` en stdin, el preview de `users delete --stdin --dry-run` imprime `user_id:9007199254740992`. No se suministró --yes y no se envió petición alguna. `TestReviewContractTypedStdinPreservesNumericIdentity` falla mostrando esa diferencia.
- Origen: `internal/generator/templates/command_endpoint.go.tmpl:537` (patrón también en599/698/791), v4.33.8. Fix de máquina: Decoder.UseNumber y rechazo de múltiples valores JSON, en todos los branches de stdin. Para una mitigación local, helper preservado de decodificación y reemplazo mecánico mínimo de callsites con ledger; no parchear84 copias sin registrar el origen.

## Verificación

- Las pruebas nuevas son overlays fuera del árbol fuente en `review-work/contract-r2/`; no se editó código del CLI en esta ronda. Comando: `GOTOOLCHAIN=go1.26.10 go test -overlay=<RUN>/review-work/contract-r2/overlay.json ./internal/cli ./internal/mcp -run '^TestReviewContract' -count=1 -v`. Ambos fallan deliberadamente reproduciendo R2-1/R2-3.
- Revisado el suite añadido en R1: RequestGuard REST/OAuth/harness y body exacto, preview de los48 comandos, precisión de vistaInput, auth timeout, page/cursor bounds, extracción de colecciones oficiales, proyecciones/scopes y checkpoints parciales. El coordinador ejecuta el full-race de todos los paquetes en paralelo; no se duplicó ese run.
- No nuevos defectos propios observados en normalización de colecciones, selección de observaciones operativas, separación de scope/proyección, o la conservación de checkpoints como parciales. Las pruebas de store/CLI/MCP con race y build ya pasaron tras los fixes de ruta/DSN en R1 (véase `review-contract-autofix-r1.md`).
- El DSN genérico de escritura sigue siendo un retro ya documentado: no se amplió la mitigación read-only a ese constructor durante esta ronda.
