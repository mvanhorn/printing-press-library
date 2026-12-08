package client

import "context"

const CapCutMCPURL = "https://www.capcut.com/api/external_mcp"

// CapCutAuthorization shares the generated credential loading and refresh lock
// with the MCP transport, whose HTTP framing is handled by the MCP client.
func (c *Client) CapCutAuthorization(ctx context.Context) (string, error) {
	return c.authHeader(ctx)
}
