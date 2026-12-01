# Vista Social CLI — polish del 29 de octubre de 2026

Modo: mid-pipeline, `STANDALONE_MODE=false`. Binario capturado: `/Users/bobe/go/bin/cli-printing-press` v4.33.9. Todos los builds, vet y pruebas de este CLI usaron `GOTOOLCHAIN=go1.26.10`.

Se verificaron 14 clones locales cuyo remoto corresponde a `mvanhorn/printing-press-library`; ninguno contiene este CLI. La copia de trabajo interna es canónica. No se ejecutaron publicaciones, mensajes, instalaciones globales, PRs, cambios de git config ni mutaciones HTTP. `publish validate` se omite por contrato mid-pipeline; el padre conserva promote y sus gates.

| Diagnóstico | Antes | Después |
| --- | ---: | ---: |
| Scorecard | 89/100 | 89/100 |
| Verify mock | 63/63, 100% | 63/63, 100% |
| Dogfood estático | PASS | PASS |
| go vet | 0 | 0 |
| Gosec propio | 3 | 0 |
| Gosec total bruto | 48 | 45, todos generados |
| Tools pendientes | 0 | 0 |
| PII pendiente | 1 | 0, 1 aceptación válida |
| Ayudas verificadas | — | 174/174 |

Cambios aplicados:

- `internal/snapshots/store.go`: conservar también el error de cierre del mirror cuando falla la inicialización, usando `errors.Join`.
- `internal/vista/auth.go`: dos supresiones gosec locales y justificadas: G101 señala una URL pública del proveedor, y G117 señala la serialización intencional que únicamente se escribe mediante reemplazo atómico de un archivo privado 0600 y verificación de permisos.
- `README.md`: ocho recetas concretas en Cookbook, ejemplos CSV y compact, y salida real de `doctor --dry-run --agent`, identificada como preview sin afirmar conectividad.
- Ledger PII: el único email proviene del ejemplo publicado en el OpenAPI del proveedor, `/v2/knowledge/list`, en una regla de escalación ficticia. La aceptación `api_provider_data` conserva URL, campo y contexto exacto. No procede de datos capturados de una cuenta.

Pruebas focales `go test ./internal/vista ./internal/snapshots` aprobadas. Build y vet completos aprobados. `verify-skill` terminó sin hallazgos. `workflow-verify` devuelve `workflow-pass` porque no hay workflow manifest; eso es un skip de esa capa, no evidencia de un workflow ejecutado.

El juicio de tools revisó los 174 comandos y las 93 entradas de endpoints contra spec oficial, catálogo y anotaciones efectivas del runtime: 45 lecturas y 48 mutaciones, cero discrepancias de clasificación. Los comandos mixtos api/remote conservan may-write; sync y snapshot capture declaran local-write; análisis ops, búsquedas locales y lecturas de observaciones declaran read-only. Los mirrors individuales están ocultos y la superficie usa orquestación con schemas completos.

Los cinco ejemplos evaluados por scorecard antes y después devuelven honestamente `no_local_mirror`, `complete:false` y `freshness:unavailable`. El qualifier mecánico es `exercised` porque se evaluaron cinco muestras; eso únicamente comprueba respuestas de estado local vacío. El output review delegado fue PASS sobre esas muestras; no evalúa relevancia, agregación ni ranking sobre filas pobladas.

**Matriz canónica posterior a polish: PASS, 415/415, cero fallos y 277 skips explícitos.** El runner emitió un nuevo `phase5-acceptance.json` con status pass y 344 archivos en el fingerprint. Se verificó que la copia en `.manuscripts/20261029-194906-a7ed25a7/proofs/phase5-acceptance.json` es byte-idéntica. El resumen sin PII es `proofs/live-dogfood-final-summary.json`. No se modificaron fuentes, metadata ni documentación tras el freeze, ni se editó manualmente ningún marcador.

Hallazgos omitidos con fundamento:

- Los 45 findings gosec restantes pertenecen a archivos con cabecera generada DO-NOT-EDIT: G115×7, G101×1, G703×1, G204×3, G201×4, G202×3, G304×14, G117×1, G302×4, G103×3 y G104×4. Están enumerados individualmente en `gosec-triage.json` como candidatos de retro del generador. No se presentan como falsos positivos en bloque ni como escaneo bruto limpio.
- Metadata derivada: el manifest aplana hijos required de los objetos opcionales sentiment/poll como parámetros leaf obligatorios. El bridge usa el schema anidado original; los tools de endpoint individuales están ocultos. La discrepancia del emisor queda documentada para retro, sin inventar required de nivel superior.
- La prosa generada agrega “Returns the new ToolSuccessResponse” incluso en lecturas. La acción del proveedor y el schema original permiten usar la operación; la mejora sistemática de esa frase corresponde al emisor.
- El scorer no mide bien el mirror, sync, freshness y OAuth personalizados. No se añadieron helpers ficticios, metadatos de sync ni deployment remoto para elevar esos puntos. Tres dimensiones permanecen explícitamente unscored, sin presentarlas como calidad cero probada.

Archivos Go modificados, exactos:

```text
internal/snapshots/store.go
internal/vista/auth.go
```

Reportes privados: `pipeline/polish/dogfood-{before,after}.json`, `verify-{before,after}.json`, `scorecard-{before,after}.json`, `skill-{before,after}.json`, `workflow-{before,after}.json`, `gosec-{before,after}.json`, `gosec-triage.json`, `tools-{before,after}.txt`, `pii-{before,after}.txt`, `all-command-judgment.json`, `all-endpoint-judgment.json`, `tools-judgment-summary.json`, `output-review.md`, `tests-fix.log`, `govet-{before,after}.log` y `changed-go-files.json`.

---POLISH-RESULT---
scorecard_before: 89
scorecard_after: 89
verify_before: 100
verify_after: 100
dogfood_before: PASS
dogfood_after: PASS
dogfood_live_matrix_before: exercised
dogfood_live_matrix_after: exercised
govet_before: 0
govet_after: 0
gosec_before: 3
gosec_after: 0
tools_audit_before: 0 pending
tools_audit_after: 0 pending
pii_audit_before: 1 pending
pii_audit_after: 0 pending
publish_validate_before: skipped (mid-pipeline)
publish_validate_after: skipped (mid-pipeline)
fixes_applied:
- Conserva error de cierre del mirror si falla inicialización de snapshots.
- Justifica dos falsos positivos OAuth mediante nosec específicos y locales.
- Amplía Cookbook a ocho recetas verificadas y documenta CSV/compact y preview real de doctor.
- Resuelve único finding PII con aceptación contextual del ejemplo oficial del proveedor.
skipped_findings:
- 45 findings gosec en archivos generados DO-NOT-EDIT enumerados para retro del generador.
- Metadata leaf required de objetos opcionales y frase de retorno genérica documentadas como discrepancias del emisor; el bridge valida schema original.
- Workflow manifest ausente y cinco muestras ops sin mirror no prueban análisis sobre datos poblados.
remaining_issues: []
ship_recommendation: ship
further_polish_recommended: no
further_polish_reasoning: La matriz canónica posterior a polish pasó 415/415 y todos los gates locales están resueltos; otra pasada repetiría el mismo trabajo.
---END-POLISH-RESULT---
