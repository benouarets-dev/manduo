package manduomcp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/benouarets-dev/manduo/api/internal/apikeys"
)

type apiKeyTransport struct {
	key    string
	tenant string
}

func (t apiKeyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	out := req.Clone(req.Context())
	out.Header.Set("Authorization", "Bearer "+t.key)
	if t.tenant != "" {
		out.Header.Set("X-Manduo-Tenant", t.tenant)
	}
	return http.DefaultTransport.RoundTrip(out)
}

// Stdio runs a local MCP bridge to the authenticated HTTP endpoint. The bridge
// has no database credentials and uses the tool catalog authorized upstream.
func Stdio(ctx context.Context, endpoint, key, tenant string) error {
	url, err := url.Parse(endpoint)
	if err != nil || url.Hostname() == "" || url.User != nil || url.Fragment != "" || url.RawQuery != "" ||
		url.EscapedPath() != "/mcp" {
		return fmt.Errorf("MANDUO_MCP_URL must be an absolute URL ending in /mcp without credentials, query or fragment")
	}
	host := url.Hostname()
	if url.Scheme != "https" && !(url.Scheme == "http" && (strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback())) {
		return fmt.Errorf("MANDUO_MCP_URL requires HTTPS outside loopback")
	}
	if !strings.HasPrefix(key, apikeys.KeyPrefix) || len(key) < 20 {
		return fmt.Errorf("MANDUO_MCP_API_KEY must contain a Manduo API key")
	}
	if tenant != "" {
		id, err := uuid.Parse(tenant)
		if err != nil || id == uuid.Nil {
			return fmt.Errorf("MANDUO_MCP_TENANT must be a non-zero UUID")
		}
		tenant = id.String()
	}
	client := &http.Client{
		Transport: apiKeyTransport{key: key, tenant: tenant},
		Timeout:   30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	upstream := &mcp.StreamableClientTransport{
		Endpoint: endpoint, HTTPClient: client, DisableStandaloneSSE: true, MaxRetries: -1,
	}
	return relay(ctx, upstream, &mcp.StdioTransport{})
}

func relay(ctx context.Context, upstream, downstream mcp.Transport) error {
	client := mcp.NewClient(&mcp.Implementation{Name: "manduo-stdio", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, upstream, nil)
	if err != nil {
		return fmt.Errorf("connect to Manduo MCP: %w", err)
	}
	defer session.Close()
	server := newServer()
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return fmt.Errorf("list Manduo MCP tools: %w", err)
		}
		server.AddTool(tool, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return session.CallTool(ctx, &mcp.CallToolParams{Name: tool.Name, Arguments: req.Params.Arguments})
		})
	}
	for resource, err := range session.Resources(ctx, nil) {
		if err != nil {
			return fmt.Errorf("list Manduo MCP resources: %w", err)
		}
		server.AddResource(resource, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return session.ReadResource(ctx, req.Params)
		})
	}
	for prompt, err := range session.Prompts(ctx, nil) {
		if err != nil {
			return fmt.Errorf("list Manduo MCP prompts: %w", err)
		}
		server.AddPrompt(prompt, func(ctx context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
			return session.GetPrompt(ctx, req.Params)
		})
	}
	err = server.Run(ctx, downstream)
	if errors.Is(err, context.Canceled) && ctx.Err() == context.Canceled {
		return nil
	}
	return err
}
