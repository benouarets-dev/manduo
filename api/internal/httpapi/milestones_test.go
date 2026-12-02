package httpapi

import (
	"net/http"
	"testing"
)

func TestMilestonesBudgetsAndGlobalBoard(t *testing.T) {
	e := setup(t)

	st, cust := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Board GmbH"}`)
	if st != http.StatusCreated {
		t.Fatalf("create customer: %d %v", st, cust)
	}
	custID := cust["id"].(string)

	st, p1 := e.do("POST", "/v1/projects", userA, tenantA, `{"customerId":"`+custID+`","title":"Webseite","billing":"hourly"}`)
	if st != http.StatusCreated {
		t.Fatalf("create project 1: %d %v", st, p1)
	}
	p1ID := p1["id"].(string)

	st, p2 := e.do("POST", "/v1/projects", userA, tenantA, `{"customerId":"`+custID+`","title":"App","billing":"fixed"}`)
	if st != http.StatusCreated {
		t.Fatalf("create project 2: %d %v", st, p2)
	}
	p2ID := p2["id"].(string)

	// Budget speichern.
	st, updated := e.do("PUT", "/v1/projects/"+p1ID, userA, tenantA, `{"title":"Webseite","externalQuoteId":null,"budgetMinutes":600,"budgetCents":120000}`)
	if st != http.StatusOK {
		t.Fatalf("update project budget: %d %v", st, updated)
	}
	if updated["budgetMinutes"].(float64) != 600 || updated["budgetCents"].(float64) != 120000 {
		t.Fatalf("unexpected budget: %+v", updated)
	}

	// Meilenstein anlegen, abschließen und auflisten.
	st, ms := e.do("POST", "/v1/projects/"+p1ID+"/milestones", userA, tenantA, `{"title":"Kickoff","dueDate":"2026-12-15","amountCents":50000}`)
	if st != http.StatusCreated {
		t.Fatalf("create milestone: %d %v", st, ms)
	}
	msID := ms["id"].(string)
	st, ms = e.do("POST", "/v1/projects/"+p1ID+"/milestones/"+msID+"/toggle", userA, tenantA, "")
	if st != http.StatusOK || ms["completedAt"] == nil {
		t.Fatalf("toggle milestone: %d %v", st, ms)
	}
	st, list := e.do("GET", "/v1/projects/"+p1ID+"/milestones", userA, tenantA, "")
	if st != http.StatusOK || len(list["items"].([]any)) != 1 {
		t.Fatalf("list milestones: %d %v", st, list)
	}

	// Aufgaben in beiden Projekten anlegen -> Global Board liefert beide.
	st, _ = e.do("POST", "/v1/projects/"+p1ID+"/tasks", userA, tenantA, `{"title":"Design","status":"todo","priority":"high"}`)
	if st != http.StatusCreated {
		t.Fatalf("create task 1: %d", st)
	}
	st, _ = e.do("POST", "/v1/projects/"+p2ID+"/tasks", userA, tenantA, `{"title":"API","status":"doing","priority":"medium"}`)
	if st != http.StatusCreated {
		t.Fatalf("create task 2: %d", st)
	}
	st, board := e.do("GET", "/v1/board", userA, tenantA, "")
	if st != http.StatusOK {
		t.Fatalf("global board: %d %v", st, board)
	}
	if len(board["items"].([]any)) != 2 {
		t.Fatalf("expected 2 tasks on global board, got %+v", board)
	}
}
