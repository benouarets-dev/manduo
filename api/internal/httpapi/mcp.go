package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/benouarets-dev/manduo/api/internal/apikeys"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/manduomcp"
)

type mcpAccessKey struct{}

type mcpAccess struct {
	token  string
	tenant uuid.UUID
	manduomcp.Access
}

func (s *server) mcpHandler(api http.Handler) http.Handler {
	servers := make(map[manduomcp.Access]*mcp.Server, 4)
	for _, billing := range []bool{false, true} {
		for _, write := range []bool{false, true} {
			access := manduomcp.Access{Billing: billing, Write: write}
			servers[access] = manduomcp.New(func(ctx context.Context, call manduomcp.Request) (map[string]any, error) {
				return callMCPAPI(ctx, api, call)
			}, access)
		}
	}
	transport := mcp.NewStreamableHTTPHandler(func(req *http.Request) *mcp.Server {
		access, _ := req.Context().Value(mcpAccessKey{}).(mcpAccess)
		return servers[access.Access]
	}, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, MaxRequestBodyBytes: 64 << 10,
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		// Manduo MCP takes credentials from native clients and does not offer a browser CORS endpoint.
		if len(r.Header.Values("Origin")) != 0 {
			http.Error(w, "Origin not allowed", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		raw, ok := bearerAPIKey(r)
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="Manduo MCP"`)
			http.Error(w, "Manduo MCP API key required", http.StatusUnauthorized)
			return
		}
		var expected uuid.UUID
		if header := r.Header.Get("X-Manduo-Tenant"); header != "" {
			var err error
			expected, err = uuid.Parse(header)
			if err != nil || expected == uuid.Nil {
				http.Error(w, "Invalid tenant UUID", http.StatusBadRequest)
				return
			}
		}
		auth := mcpAccess{token: raw}
		err := apikeys.WithScopedAPIKey(r.Context(), s.pool, raw, expected, apikeys.ScopeMCP, func(_ pgx.Tx, actor database.Actor) error {
			auth.tenant = actor.TenantID
			auth.Write = actor.Role.CanTrack()
			auth.Billing = actor.BillingRead
			return nil
		})
		if err != nil {
			p := toProblem(err)
			if p.Status == http.StatusUnauthorized {
				w.Header().Set("WWW-Authenticate", `Bearer realm="Manduo MCP", error="invalid_token"`)
			}
			if p.Status >= 500 {
				s.log.ErrorContext(r.Context(), "MCP key authentication failed", "error", err)
			}
			http.Error(w, p.Title, p.Status)
			return
		}
		ctx := context.WithValue(r.Context(), mcpAccessKey{}, auth)
		transport.ServeHTTP(w, r.WithContext(ctx))
	})
}

func callMCPAPI(ctx context.Context, api http.Handler, call manduomcp.Request) (map[string]any, error) {
	access, ok := ctx.Value(mcpAccessKey{}).(mcpAccess)
	if !ok {
		return nil, errors.New("MCP authentication context missing")
	}
	var body []byte
	if call.Body != nil {
		var err error
		body, err = json.Marshal(call.Body)
		if err != nil {
			return nil, err
		}
	}
	target := url.URL{Path: call.Path, RawQuery: call.Query.Encode()}
	r, err := http.NewRequestWithContext(ctx, call.Method, target.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Authorization", "Bearer "+access.token)
	r.Header.Set("X-Manduo-Tenant", access.tenant.String())
	if call.Body != nil {
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", call.OperationID)
	}
	out := &mcpAPIResponse{header: make(http.Header)}
	api.ServeHTTP(out, r)
	if out.tooLarge {
		return nil, errors.New("Manduo response exceeds the MCP limit. Request fewer records or narrower filters.")
	}
	if out.status >= http.StatusInternalServerError {
		return nil, errors.New("Manduo API is temporarily unavailable")
	}
	if out.status >= http.StatusBadRequest {
		var p problem
		if json.Unmarshal(out.body.Bytes(), &p) == nil && p.Code != "" {
			return nil, fmt.Errorf("Manduo API %d (%s)", out.status, p.Code)
		}
		return nil, fmt.Errorf("Manduo API %d", out.status)
	}
	var data map[string]any
	decoder := json.NewDecoder(&out.body)
	decoder.UseNumber()
	if err := decoder.Decode(&data); err != nil {
		return nil, errors.New("Manduo API returned an invalid object")
	}
	return data, nil
}

type mcpAPIResponse struct {
	header   http.Header
	status   int
	body     bytes.Buffer
	tooLarge bool
}

func (r *mcpAPIResponse) Header() http.Header { return r.header }

func (r *mcpAPIResponse) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
}

func (r *mcpAPIResponse) Write(data []byte) (int, error) {
	r.WriteHeader(http.StatusOK)
	if r.tooLarge || r.body.Len()+len(data) > 2<<20 {
		r.tooLarge = true
		return len(data), nil
	}
	return r.body.Write(data)
}
