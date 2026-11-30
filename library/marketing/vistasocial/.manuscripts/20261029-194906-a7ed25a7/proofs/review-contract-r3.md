# Phase17 — ronda3 final — mantenibilidad y contrato API/MCP

**Veredicto sobre el árbol final de esta ronda: PASS; cero hallazgos concretos pendientes en el scope revisado.** Se revisó todo el scope original, no sólo los cambios propios: CLI, client, store, MCP excluyendo cobratree, cmd, vista, ops y snapshots. No se editó fuente desde este reviewer y no hubo llamadas externas ni cambios a cuentas. Fixtures, overlays y bases de prueba son sintéticos.

## Cambios verificados y regresiones cerradas

- Todos los93 comandos API2 pasan por el bridge preservado de `vista_writes.go`; los48 writes siguen en preview salvo ejecución explícita. Los nombres de flags generados se conservan. El validador común y RequestGuard aplican el contrato en REST/OAuth y bloquean mutaciones de harness. Obtener metadata de un write continúa siendo sólo lectura de registro.
- R2-3 ya está mitigado en la ruta pública: stdin usa Decoder.UseNumber antes de api call; JSON de arrays/objetos conserva números exactos. El wrapper de flags numéricos conserva también la lexema escalar antes de que pflag la redondee. Se mantienen captions literales, thumbnail URL y offset cero, y customization.video_processing=true.
- Durante la revisión se detectó que el bridge nuevo exigía JSON para los antiguos string-list flags y que posts.profile_id escalar quedaba como string pese a su anyOf(integer,integer[]). El coordinador corrigió ambos antes de este veredicto: ParseStringList sólo para arrays de strings y selección de JSON escalar para schemas que no admiten string. Ya no hay hallazgo pendiente. Los tests finales de CSV_tags, URL única y perfiles escalares pasan.
- El overlay independiente `review-work/contract-r3/overlay.json` comprueba compatibilidad con URL única, CSV de grupos, valor explícito vacío y CSV de tags. Sus cuatro casos pasan en el árbol final, sin construir cliente ni hacer HTTP.
- Revisión estática de todos los schemas: no hay colisiones entre paths de campos al normalizar sus nombres para enlazar flags; los tests preservados verifican bindings de los93 endpoints.
- Metadata MCP: los93 IDs ya devuelven schema/fields/required/effect, incluyendo me.me y posts.save. Contexto describe OAuth primario, REST opcional, número real de tools y code orchestration. El helper preservado cabe en el presupuesto de respuesta y no crea clientes de API.
- Scope de snapshots: cliente REST ya ligado y scope actual deben concordar antes de cada página y antes de abrir/persistir el mirror. OAuth runtime fija la sesión de login. Los cambios de credenciales durante captura abortan antes de crear la base destino; pruebas de OAuth y REST cubren ambos lados del fetch.
- Config.Headers ya no puede seleccionar una cuenta distinta del scope: ValidateAuthConfig se aplica antes de instalar transportes, en ScopeKey y en la comprobación del cliente ligado a snapshot. x-api-key distinto y Authorization/Cookie se rechazan; una repetición idéntica de la clave canónica o headers ordinarios mantienen el contrato.
- Locks de credenciales de red ahora respetan context/deadline; lecturas de sesión ya establecida no esperan un refresh. Login mantiene timeout de red separado del callback. No se vio una nueva regresión de refresh/login/logout en la revisión de contrato.
- DSN read-only y escritura comparten el constructor file URL de path literal y opciones estructuradas. Se preservan readonly a nivel de driver y WAL/pragmas. MCP y CLI comparten el archivo scoped real. Snapshots mantienen checks de proyección/scope, page/cursor bounds, repetición y checkpoints parciales.
- Entry points cmd, manejo de errores y provenance no presentan un nuevo defecto concreto; los93 API2 POST no usan la caché GET genérica, por lo que la procedencia live del bridge no confunde ese caché con un fetch de POST.

## Verificación final

PASS con GOTOOLCHAIN=go1.26.10:

```
go test ./internal/cli ./internal/mcp ./internal/store ./internal/vista ./internal/snapshots ./internal/ops -run 'Test(VistaEveryTyped|VistaTyped|VistaInputRetains|VistaGet|VistaMCPContext|VistaMCPStore|VistaReadOnly|VistaWrite|VistaSnapshot|RequestGuard|ScopeKeyReadsEstablished|CredentialLockWait)' -count=1
```

Resultados: cli1.645s; mcp0.527s; store0.929s; vista1.157s. Los paquetes snapshots/ops compilaron pero el regex de esta prueba focal no seleccionó sus tests; su revisión amplia y ejecución full-race corresponde al coordinador y al reviewer de corrección. No se afirma que este comando focal haya ejecutado sus tests.

PASS adicional independiente:

```
go test -overlay=<RUN>/review-work/contract-r3/overlay.json ./internal/cli -run '^TestReviewContractStringList' -count=1 -v
```

Los cuatro casos CSV/único/vacío pasaron. El primer run focal encontró el fallo scalar profile_id en el test nuevo del coordinador; se volvió a correr después de la corrección y quedó verde, como reflejan los resultados anteriores.

## Retro separado y preservación

No hay un nuevo retro pendiente de mitigación local identificado en esta ronda. Se conservan los orígenes de máquina y los puntos de enlace documentados en `review-contract-autofix-r1.md` y `review-contract-autofix-r2.md`: MCPStorePath, constructores DSN, metadata get/context y los parsers generados anteriores. El hecho de que sus templates requieran corrección upstream no invalida las mitigaciones preservadas activas y verificadas del build local. No se cambió cliutil ni cobratree.

Convergencia de este reviewer: findings propios y de contrato despejados en el árbol final de ronda3; mantener los retro para corregir la generación futura.

Verificación adicional sobre las últimas fuentes estables (incluye ValidateAuthConfig): PASS `GOTOOLCHAIN=go1.26.10 go test ./internal/vista ./internal/cli -run 'Test(AuthHeadersCannot|VistaTypedStringLists|VistaTypedScalar|VistaSnapshot|RequestGuard)' -count=1`. Sin nuevos hallazgos después de esas correcciones finales.

## Readback de cierre de la misma ronda3

Revisadas las dos últimas mitigaciones pequeñas del árbol final: validateOpsInputs convierte IDs aceptados (espacios/ceros iniciales) a la representación decimal canónica que usan scopes y filtros; auth set-token declara destructive-at-auth, sale por dry-run antes de leer stdin y se niega en cualquier harness, conservando el RunE normal fuera del harness. La canonicalización modifica los elementos de la slice compartida de ProfileIDs y por tanto llega al selector posterior; no hay pérdida por el struct pasado por valor. El wrapper de auth corre en RunE tras NoArgs, antes de readSecretFromStdin y de cualquier carga/guardado de token.

PASS explícito sobre este readback: `GOTOOLCHAIN=go1.26.10 go test ./internal/cli -run 'Test(VistaAuthTokenHarnessAndDryRunNeverReadOrSave|OpsProfileIDsCanonicalizedBeforeFiltering)$' -count=1 -v` (cli0.544s). El reader que falla si alguien intenta leer stdin no fue invocado en verify, dogfood ni dry-run. Sin nuevos hallazgos; se mantiene PASS final de ronda3 y el scope completo revisado previamente. No se abrió una ronda4 ni se editó fuente desde este reviewer.
