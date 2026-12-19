# Alcance propuesto de capcut-pp-cli

El cliente en Go se conectará al MCP oficial de CapCut. El [catálogo completo](capcut-mcp-tool-catalog.json) contiene 36 herramientas. Las cinco funciones que requieren cuenta se verificarán con OAuth usando el contexto real de la terminal. Si una función depende del cliente de escritorio, se revisará el alcance antes de construirla.

## Funciones base

| # | Función | Fuente | Implementación | Verificación |
| --- | --- | --- | --- | --- |
| 1 | Iniciar sesión y renovar acceso | Metadatos OAuth oficiales | capcut-pp-cli auth login | Flujo de código con PKCE S256, retorno local, persistencia protegida y pruebas de estado y renovación. |
| 2 | Verificar la cuenta | `capcut_get_profile` | capcut-pp-cli account status | Perfil autorizado y error de autorización diferenciados. |
| 3 | Inspeccionar el catálogo y los esquemas | MCP `tools/list` | capcut-pp-cli tools list | Descubrimiento real, con la opción de consultar el esquema de una herramienta. |
| 4 | Buscar plantillas y retomar búsquedas | `capcut_template_search`, `capcut_template_search_poll_v2`, `templates_preview_v2` | capcut-pp-cli templates find | Seguimiento con tiempo límite, resultados, ID para recuperación y errores de CapCut. |
| 5 | Buscar música, efectos y otros recursos | `search_capcut_material` | capcut-pp-cli materials find | Resultados reales para los tipos permitidos por el servicio. CapCut indica escritorio. |
| 6 | Inspeccionar un borrador existente | `get_stdraft_snapshot` | capcut-pp-cli drafts get | Lee un borrador de prueba autorizado por su ID. CapCut indica escritorio. |
| 7 | Estimar créditos de una variante | `capcut_estimate_generation_credits` | capcut-pp-cli credits estimate | Muestra el costo cotizado y los parámetros, sin iniciar una generación. |

## Funciones adicionales

Las cinco requieren implementación en Go. Los casos de prueba se pueden reproducir con archivos locales.

| # | Función | Comando | Buildability | Uso | Puntuación |
| --- | --- | --- | --- | --- | --- |
| 1 | Selección de referencias | `shortlist compose` | hand-code | Reúne plantillas y materiales elegidos, deduplica por tipo e ID y exporta JSON o Markdown. | 8/10 |
| 2 | Inventario de clips | `footage manifest` | hand-code | Preserva el orden de los archivos y señala nombres repetidos, tamaños y extensiones. | 8/10 |
| 3 | Revisión de borradores | `drafts review` | hand-code | Compara dos borradores STDraft y comprueba posiciones y duraciones de segmentos seleccionados. | 8/10 |
| 4 | Comparación de cotizaciones | `credits compare` | hand-code | Compara estimaciones guardadas, conserva el contexto de cada precio y calcula cuánto cabe en un presupuesto. | 8/10 |
| 5 | Validación de solicitudes | `workflow preflight` | hand-code | Comprueba los argumentos de una solicitud contra el esquema observado y muestra los requisitos de cliente o autorización. | 8/10 |

## Cobertura restante del catálogo

- La subida de medios, los cortes automáticos, los subtítulos, la generación, la edición de borradores y los controles de tarjetas quedan fuera de esta propuesta. La referencia completa identifica cada RPC si se amplía el alcance.
- El inicio de sesión debe completarse en la página de CapCut. La prueba inicial usará operaciones de consulta y una búsqueda de plantillas. Una prueba con un borrador existente requiere un ID de prueba autorizado.
- La promoción a la biblioteca depende de las verificaciones estructurales y de una prueba autenticada de cada función de red incluida.
