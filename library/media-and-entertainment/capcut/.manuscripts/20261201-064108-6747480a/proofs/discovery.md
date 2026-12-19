# Pruebas de descubrimiento de CapCut

Fecha de la ejecución: 1 de diciembre de 2026.

| Prueba | Resultado |
| --- | --- |
| Manifiesto `.mcp.json` del paquete oficial 0.3.3 | `capcut_creation`, Streamable HTTP en `https://www.capcut.com/api/external_mcp`, mismo recurso OAuth |
| Inicialización MCP | HTTP 200 SSE, protocolo 2025-06-18, servidor v1.15.17 |
| Notificación de inicialización | HTTP 202 |
| Catálogo `tools/list` | HTTP 200 SSE, 36 herramientas, sin cursor restante. El catálogo preserva sus esquemas de entrada y de salida. |
| Perfil, búsqueda de plantillas/materiales y cotización de créditos sin autorización | HTTP 200, error MCP y reto OAuth en los cuatro casos. |
| [Metadatos del recurso OAuth](https://www.capcut.com/.well-known/oauth-protected-resource/api/external_mcp) | HTTP 200, `capcut:mcp` |
| [Metadatos del servidor OAuth](https://www.capcut.com/.well-known/oauth-authorization-server/api/external_mcp/oauth) | HTTP 200, cliente público, PKCE S256, concesiones de código y renovación. |
| Registro de un cliente público con retorno local | HTTP 201, URI de retorno aceptada. |
| Inicio de autorización con PKCE | HTTP 302 hacia `/login` de CapCut, sin error OAuth en la primera respuesta. |
| Autorización y herramientas con cuenta | Pendientes. La prueba terminó antes de iniciar sesión. |

Los resultados de autorización, las operaciones, el acceso por región y la disponibilidad fuera del cliente oficial se verifican por separado. El material de prueba se limitará al flujo elegido.
