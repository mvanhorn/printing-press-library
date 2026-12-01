# Auth findings — 2026-10-29

The user authorized creating and obtaining a key from the logged-in Chrome session. The account Integrations UI explicitly states the current plan does not offer API-key integrations and places Vista Social API under upgrade-only integrations. No key was generated or rotated. OAuth MCP is available in the same UI. Public OAuth metadata advertises dynamic registration, authorization code PKCE S256, refresh tokens, and loopback redirect support per vendor documentation. Awaiting explicit choice of MCP-backed runtime versus REST with deferred authenticated tests. No plan upgrade is authorized.

Evidence: https://vistasocial.com/settings/preferences/integrations; https://mcp.vistasocial.com/.well-known/oauth-authorization-server
