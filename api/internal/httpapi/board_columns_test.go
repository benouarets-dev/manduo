package httpapi

import (
	"fmt"
	"testing"
)

func TestProjectBoardColumns(t *testing.T) {
	p, _ := setupPortal(t)
	project := func(title string) string {
		return p.as(201, "POST", "/projects", fmt.Sprintf(`{"customerId":%q,"title":%q,"billing":"fixed"}`, p.customer, title))["id"].(string)
	}
	first, second := "/projects/"+project("Erstes"), "/projects/"+project("Zweites")
	columns := first + "/board/columns"
	created := p.as(201, "POST", columns, `{"name":"Kundenfeedback","status":"review"}`)
	id := created["id"].(string)
	p.as(422, "POST", columns, `{"name":"kundenfeedback","status":"doing"}`)
	p.as(404, "PUT", second+"/board/columns/"+id, `{"name":"Fremd"}`)
	p.as(200, "PUT", columns+"/"+id, `{"name":"Rückmeldung"}`)

	regular := p.as(201, "POST", first+"/tasks", `{"title":"Standard","status":"review"}`)
	body := fmt.Sprintf(`{"title":"Öffentlich","status":"review","boardColumnId":%q,"public":true}`, id)
	item := p.as(201, "POST", first+"/tasks", body)
	task := item["id"].(string)
	p.as(422, "POST", second+"/tasks", body)
	p.as(422, "POST", first+"/tasks", fmt.Sprintf(`{"title":"Falsch","status":"done","boardColumnId":%q}`, id))

	put := p.as(200, "PUT", first+"/tasks/"+task, `{"title":"Bearbeitet","status":"review","public":true}`, "If-Match", `"1"`)
	if put["boardColumnId"] != id {
		t.Fatalf("editing lost the column: %v", put)
	}
	p.as(412, "PUT", first+"/tasks/"+task, `{"title":"Veraltet","status":"review","public":true}`, "If-Match", `"1"`)
	p.as(200, "POST", first+"/tasks/"+regular["id"].(string)+"/move", fmt.Sprintf(
		`{"status":"review","boardColumnId":%q,"before":%q}`, id, task))
	status, portalTasks := p.portal("GET", first+"/tasks", "muster", "")
	p.expect(200, status, portalTasks)
	if portalTasks["items"].([]any)[0].(map[string]any)["boardColumnId"] != nil {
		t.Fatal("internal column ID exposed to portal")
	}
	status, _ = p.do("GET", "/v1"+first+"/board", userB, tenantB, "")
	p.expect(404, status, nil)

	board := p.as(200, "GET", first+"/board", "")
	checkOrder := func(board map[string]any, column any) {
		t.Helper()
		items := board["items"].([]any)
		if len(items) != 2 ||
			items[0].(map[string]any)["id"] != regular["id"] ||
			items[1].(map[string]any)["id"] != task ||
			items[0].(map[string]any)["boardColumnId"] != column ||
			items[1].(map[string]any)["boardColumnId"] != column {
			t.Fatalf("unexpected order or column: %v", items)
		}
	}
	checkOrder(board, id)
	if col := board["columns"].([]any)[0].(map[string]any); col["name"] != "Rückmeldung" {
		t.Fatalf("unexpected column: %v", col)
	}
	p.as(200, "DELETE", columns+"/"+id, "")
	board = p.as(200, "GET", first+"/board", "")
	checkOrder(board, nil)
	if len(board["columns"].([]any)) != 0 {
		t.Fatalf("deleted column is still visible: %v", board)
	}
}
