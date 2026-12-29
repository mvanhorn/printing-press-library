## Customer model

### Editora de redes que prepara una tanda de videos verticales

Hoy consulta plantillas en CapCut y busca música y efectos por separado. Cada semana arma una selección para el equipo antes de empezar el corte. Su principal fricción es reunir las referencias elegidas, con sus nombres y enlaces, en un archivo que alguien más pueda usar.

### Productor que entrega cortes editables

Hoy reúne clips, revisa el plan de edición y entrega un borrador para que otra persona lo refine. Cada semana prepara los insumos de un corte o revisa un borrador actualizado. Le cuesta detectar nombres duplicados antes de subir archivos y comprobar después que una revisión respetó los segmentos acordados.

### Productora que cotiza variantes de generación

Hoy revisa la estimación que CapCut muestra para cada combinación de modelo, duración y resolución. Cada semana compara variantes antes de aprobar una pieza. Su principal fricción es conservar los parámetros junto con cada estimación y saber si puede ejecutar el flujo desde el cliente que tiene abierto.

## Candidates (pre-cut)

| Función | Comando | Resultado y persona | Origen | Long Description | Veredicto |
|---|---|---|---|---|---|
| Selección para el equipo | `shortlist compose` | Combina plantillas y materiales elegidos en una lista de referencias para la editora. | (a), (c) | `none` | Mantener |
| Inventario de clips | `footage manifest` | Conserva el orden de los archivos y detecta nombres duplicados e insumos inadmisibles para el productor. | (a), (b) | Revisa archivos que vas a entregar a CapCut. Usa `workflow preflight` para revisar los parámetros y requisitos de un flujo. | Mantener |
| Revisión entre versiones | `drafts review` | Comprueba que un borrador actualizado preserve los segmentos de video o audio que el productor designó. | (a), (b) | `none` | Mantener |
| Comparación de cotizaciones | `credits compare` | Ordena las estimaciones de una tanda y calcula totales para la productora. | (a), (b) | `none` | Mantener |
| Revisión previa del flujo | `workflow preflight` | Valida argumentos, host, requisitos de autorización y pasos de aprobación según el catálogo. | (a), (f) | Revisa una solicitud de CapCut contra el contrato de sus herramientas. Usa `footage manifest` para revisar los archivos fuente. | Mantener |
| Historial global | `shortlist sync` | Descarga búsquedas y selecciones previas de la cuenta para la editora. | (c) | `none` | Cortar. El catálogo carece de una lista global demostrada. |
| Validación de códecs | `footage probe` | Inspecciona pistas y códecs para el productor antes de abrir un corte. | (a), (b) | `none` | Cortar. Exige un binario adicional y una matriz de compatibilidad sin respaldo en el catálogo. |
| Diferencias generales | `drafts diff` | Imprime todos los cambios de un borrador para el productor. | (b) | `none` | Cortar. El paquete oficial ofrece un comparador de bajo nivel. |
| Traspaso automático del corte | `drafts auto-handoff` | Sube archivos, inicia el corte y envía el plan para el productor. | (a), (b) | `none` | Cortar. Depende de operaciones protegidas y de una confirmación que la CLI tendría que conservar. |
| Estimación offline | `credits predict` | Predice el costo de futuras variantes para la productora. | (b), (c) | `none` | Cortar. El precio depende de condiciones de cuenta y parámetros que el servicio resuelve en vivo. |
| Reanudar búsqueda | `templates resume` | Consulta el estado de una búsqueda interrumpida para la editora. | (f) | `none` | Cortar. La cobertura base incluye `templates status` a partir del ID. |

## Survivors and kills

### Survivors

| # | Feature | Command | Score | Buildability | How It Works | Evidence | Long Description |
|---|---|---|---|---|---|---|---|
| 1 | Selección para el equipo | `shortlist compose` | 8/10 | hand-code | Combina selecciones explícitas de plantillas y materiales en JSON o Markdown, deduplica por tipo e ID y conserva enlaces duraderos presentes en los insumos. | La editora lo usaría en cada tanda semanal. El catálogo ofrece búsqueda y presentación de plantillas y búsqueda de materiales por separado. Se prueba con dos insumos locales y deduplicación conocida. | `none` |
| 2 | Inventario de clips | `footage manifest` | 8/10 | hand-code | Lee los archivos indicados en orden y genera el inventario con nombre base y tamaño, comprobando sufijos permitidos para el corte y colisiones de nombre sin iniciar una subida. | El productor lo usaría al preparar cada tanda. `capcut_asset_upload_credential` exige `file_name` y `size_bytes`. `capcut_ailab_start_edit` exige nombres únicos, extensiones compatibles y orden explícito. Se prueba con archivos locales controlados. | Revisa archivos que vas a entregar a CapCut. Usa `workflow preflight` para revisar los parámetros y requisitos de un flujo. |
| 3 | Revisión entre versiones | `drafts review` | 8/10 | hand-code | Compara dos STDrafts proporcionados por el usuario e informa si cambió la presencia, posición o duración de los segmentos protegidos, con salida estructurada para QA. | El productor lo usaría al revisar cambios de captions o música cada semana. El paquete oficial 0.3.3 incluye `reference/merge_diff.md` y `reference/validation.md`, que documentan la revisión de rangos y preservación del video. Se prueba con dos borradores aprobados y cambios de tiempo conocidos. | `none` |
| 4 | Comparación de cotizaciones | `credits compare` | 8/10 | hand-code | Lee cotizaciones guardadas con sus parámetros, calcula totales de la tanda y muestra qué variantes caben dentro del tope indicado, con la fecha de cada estimación. | La productora lo usaría al cotizar variantes semanales. `capcut_estimate_generation_credits` contempla modelo, duración, resolución y cantidad. El cálculo se prueba con cotizaciones locales. La importación directa queda sujeta a verificar el formato de la respuesta autorizada. | `none` |
| 5 | Revisión previa del flujo | `workflow preflight` | 8/10 | hand-code | Cruza el JSON de una solicitud con los esquemas y restricciones publicados para indicar argumentos inválidos, requisitos de host y pasos que necesitan autorización. | La productora y el productor lo usarían antes de enviar sus tandas. El catálogo público deja ver restricciones `Desktop only`, campos requeridos y pasos protegidos. Se prueba con el catálogo observado y solicitudes válidas e inválidas. | Revisa una solicitud de CapCut contra el contrato de sus herramientas. Usa `footage manifest` para revisar los archivos fuente. |

### Killed candidates

| Función | Motivo | Candidato superviviente más cercano |
|---|---|---|
| Historial global | La API observada devuelve identificadores por búsqueda y carece de una lista de historial confirmada. | `shortlist compose` |
| Validación de códecs | La compatibilidad por códec carece de un contrato verificable en el catálogo. | `footage manifest` |
| Diferencias generales | El SDK del plugin ya ofrece diferencias estructurales. Para el traspaso importa comprobar cuáles de los cambios violan las condiciones del editor. | `drafts review` |
| Traspaso automático del corte | Requiere validar la elegibilidad del host y conservar la decisión del usuario en el flujo de edición. | `workflow preflight` |
| Estimación offline | El contrato solo respalda cotizaciones del servicio para parámetros y cuenta concretos. | `credits compare` |
| Reanudar búsqueda | El comando base `templates status` cubre el seguimiento con el ID entregado por CapCut. | `shortlist compose` |
