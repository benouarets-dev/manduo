package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type testMCPAuth struct {
	key    string
	tenant string
}

func (a testMCPAuth) RoundTrip(req *http.Request) (*http.Response, error) {
	out := req.Clone(req.Context())
	out.Header.Set("Authorization", "Bearer "+a.key)
	if a.tenant != "" {
		out.Header.Set("X-Manduo-Tenant", a.tenant)
	}
	return http.DefaultTransport.RoundTrip(out)
}

func TestMCP(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	server := httptest.NewServer(e.h)
	t.Cleanup(server.Close)

	newKey := func(scopes string) (secret, id string) {
		t.Helper()
		status, key := e.do("POST", "/v1/api-keys", userA, tenantA,
			`{"name":"MCP test","scopes":`+scopes+`}`)
		e.expect(201, status, key)
		return key["secret"].(string), key["key"].(map[string]any)["id"].(string)
	}
	checkHTTP := func(key, tenant, origin string, want int) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		if key != "" {
			r.Header.Set("Authorization", "Bearer "+key)
		}
		if tenant != "" {
			r.Header.Set("X-Manduo-Tenant", tenant)
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		e.h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("MCP HTTP status = %d, want %d", w.Code, want)
		}
	}
	connect := func(key string) *mcp.ClientSession {
		t.Helper()
		client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1.0.0"}, nil)
		session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
			Endpoint:             server.URL + "/mcp",
			HTTPClient:           &http.Client{Transport: testMCPAuth{key: key}},
			DisableStandaloneSSE: true,
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = session.Close() })
		return session
	}
	tools := func(session *mcp.ClientSession) []string {
		t.Helper()
		result, err := session.ListTools(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, tool := range result.Tools {
			names = append(names, tool.Name)
		}
		return names
	}
	call := func(session *mcp.ClientSession, tool string, args map[string]any) map[string]any {
		t.Helper()
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil || result.IsError {
			t.Fatalf("%s: result=%+v error=%v", tool, result, err)
		}
		out, ok := result.StructuredContent.(map[string]any)
		if !ok {
			t.Fatalf("%s returned %T, want an object", tool, result.StructuredContent)
		}
		return out
	}

	regularKey, _ := newKey(`["read"]`)
	readKey, readID := newKey(`["read","mcp"]`)
	writeWithoutBilling, _ := newKey(`["write","mcp"]`)
	writeKey, _ := newKey(`["write","billing:read","mcp"]`)
	status, insufficient := e.do("POST", "/v1/api-keys", userA, tenantA, `{"name":"Incomplete","scopes":["mcp"]}`)
	e.expect(422, status, insufficient)
	checkHTTP("", "", "", 401)
	checkHTTP("mdu_invalid_token_that_is_long_enough", "", "", 401)
	checkHTTP(regularKey, "", "", 403)
	checkHTTP(readKey, tenantB, "", 403)
	checkHTTP(readKey, "", "https://example.test", 403)

	reader, writer := connect(readKey), connect(writeKey)
	readerTools, writerTools := tools(reader), tools(writer)
	if !slices.Contains(readerTools, "list_customers") || slices.Contains(readerTools, "create_ticket") || slices.Contains(readerTools, "list_invoices") {
		t.Fatalf("unexpected read catalog: %v", readerTools)
	}
	if !slices.Contains(writerTools, "create_ticket") || !slices.Contains(writerTools, "list_invoices") {
		t.Fatalf("unexpected write catalog: %v", writerTools)
	}
	if names := tools(connect(writeWithoutBilling)); slices.Contains(names, "list_invoices") || !slices.Contains(names, "create_ticket") {
		t.Fatalf("unexpected write-only catalog: %v", names)
	}
	denied, err := reader.CallTool(ctx, &mcp.CallToolParams{Name: "create_ticket"})
	if err == nil && !denied.IsError {
		t.Fatal("read key was allowed to call a write tool")
	}
	if _, err := reader.ReadResource(ctx, &mcp.ReadResourceParams{URI: "manduo://billing/work"}); err == nil {
		t.Fatal("read key was allowed to access the billing resource")
	}
	resources, err := writer.ListResources(ctx, nil)
	if err != nil || len(resources.Resources) != 2 {
		t.Fatalf("resources: %+v %v", resources, err)
	}
	workspace, err := reader.ReadResource(ctx, &mcp.ReadResourceParams{URI: "manduo://workspace"})
	if err != nil || len(workspace.Contents) != 1 || !strings.Contains(workspace.Contents[0].Text, "tenantSlug") {
		t.Fatalf("workspace resource: %+v %v", workspace, err)
	}
	review, err := writer.GetPrompt(ctx, &mcp.GetPromptParams{Name: "billing_review"})
	if err != nil || len(review.Messages) != 1 {
		t.Fatalf("billing prompt: %+v %v", review, err)
	}

	status, own := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Manduo MCP customer"}`)
	e.expect(201, status, own)
	status, other := e.do("POST", "/v1/customers", userB, tenantB, `{"kind":"organization","name":"Manduo MCP foreign customer"}`)
	e.expect(201, status, other)
	list := call(reader, "list_customers", map[string]any{"search": "Manduo MCP", "limit": 1})
	items := list["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["id"] != own["id"] || fmt.Sprint(list["total"]) != "1" {
		t.Fatalf("tenant list: %v", list)
	}
	inaccessible, err := reader.CallTool(ctx, &mcp.CallToolParams{Name: "get_customer", Arguments: map[string]any{"id": other["id"]}})
	if err != nil || !inaccessible.IsError {
		t.Fatalf("foreign record: %+v %v", inaccessible, err)
	}

	args := map[string]any{"customerId": own["id"], "operationId": uuid.NewString(), "type": "support", "subject": "MCP ticket", "body": "Test ticket"}
	first := call(writer, "create_ticket", args)
	second := call(writer, "create_ticket", args)
	if first["id"] != second["id"] || e.count("SELECT count(*) FROM tickets") != 1 {
		t.Fatal("retry created a second ticket")
	}
	call(writer, "add_ticket_note", map[string]any{"ticketId": first["id"], "operationId": uuid.NewString(), "body": "Internal note"})
	messages := call(writer, "list_ticket_messages", map[string]any{"id": first["id"], "limit": 1})
	if !messages["items"].([]any)[0].(map[string]any)["internal"].(bool) {
		t.Fatalf("expected internal note: %v", messages)
	}
	call(writer, "list_invoices", map[string]any{"status": "open"})
	status, project := e.do("POST", "/v1/projects", userA, tenantA,
		fmt.Sprintf(`{"customerId":%q,"title":"MCP project","billing":"hourly"}`, own["id"]))
	e.expect(201, status, project)
	task := call(writer, "create_project_task", map[string]any{
		"projectId": project["id"], "operationId": uuid.NewString(), "title": "Internal task",
	})
	tasks := call(reader, "list_project_tasks", map[string]any{"id": project["id"], "page": 1})
	if task["public"] != false || len(tasks["items"].([]any)) != 1 {
		t.Fatalf("unexpected task visibility or count: %v / %v", task, tasks)
	}
	status, revoke := e.do("POST", "/v1/api-keys/"+readID+"/revoke", userA, tenantA, "")
	e.expect(200, status, revoke)
	if _, err := reader.ListTools(ctx, nil); err == nil {
		t.Fatal("existing client could still call MCP after revocation")
	}
}
