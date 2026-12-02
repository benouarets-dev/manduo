package httpapi

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
)

type portalEnv struct {
	env
	customer string
}

// portal ruft die API als Ansprechpartner des Kunden auf.
func (e portalEnv) portal(method, path, user, body string, headers ...string) (int, map[string]any) {
	e.t.Helper()
	return e.do(method, "/v1/portal"+path, user, tenantA, body, append([]string{"X-Manduo-Customer", e.customer}, headers...)...)
}

func (e portalEnv) staff(want int, method, path, body string, headers ...string) map[string]any {
	e.t.Helper()
	status, out := e.do(method, "/v1/customers/"+e.customer+path, userA, tenantA, body, headers...)
	e.expect(want, status, out)
	return out
}

func (e portalEnv) accept(want int, user, tenant, token string) {
	e.t.Helper()
	status, body := e.do("POST", "/v1/invitations/accept", user, tenant, `{"token":"`+token+`"}`)
	e.expect(want, status, body)
}

// setupPortal legt HMA mit dem aktiven Admin "muster" an.
func setupPortal(t *testing.T) (portalEnv, string) {
	e := portalEnv{env: setup(t)}
	status, c := e.do("POST", "/v1/customers", userA, tenantA, org)
	e.expect(201, status, c)
	e.customer = c["id"].(string)
	id := e.staff(201, "POST", "/contacts", `{"firstName":"Max","lastName":"Muster","email":"muster@hma.example","role":"admin"}`)["id"].(string)
	e.accept(200, "muster", tenantA, e.staff(201, "POST", "/contacts/"+id+"/invitation", "")["token"].(string))
	return e, id
}

func (e portalEnv) addOtto() string {
	e.t.Helper()
	status, otto := e.portal("POST", "/contacts", "muster", `{"firstName":"Otto","lastName":"Otto","email":"otto@hma.example"}`)
	e.expect(201, status, otto)
	id := otto["id"].(string)
	status, inv := e.portal("POST", "/contacts/"+id+"/invitation", "muster", "")
	e.expect(201, status, inv)
	e.accept(200, "otto", tenantA, inv["token"].(string))
	return id
}

func TestCustomerAdminManagesEmployees(t *testing.T) {
	e, muster := setupPortal(t)
	otto := e.addOtto()

	status, body := e.portal("GET", "/me", "otto", "")
	e.expect(200, status, body)
	if body["contact"].(map[string]any)["role"] != "employee" {
		t.Fatalf("me: %v", body)
	}
	for _, tt := range [][2]string{{"GET", "/contacts"}, {"POST", "/contacts"}, {"PUT", "/contacts/" + muster}, {"POST", "/contacts/" + muster + "/disable"}, {"POST", "/contacts/" + otto + "/invitation"}} {
		status, body := e.portal(tt[0], tt[1], "otto", `{}`, "If-Match", `"1"`)
		e.expect(403, status, body)
	}
	// Endkunden erreichen die Verwaltung nicht.
	for _, path := range []string{"/v1/customers", "/v1/stats", "/v1/customers/" + e.customer} {
		status, body := e.do("GET", path, "muster", tenantA, "")
		e.expect(403, status, body)
	}
	// Der eigene Zugang ist geschützt.
	status, body = e.portal("POST", "/contacts/"+muster+"/disable", "muster", "")
	e.expect(409, status, body)
	status, me := e.portal("GET", "/me", "muster", "")
	e.expect(200, status, me)
	status, body = e.portal("PUT", "/contacts/"+muster, "muster", `{"firstName":"Max","lastName":"Muster","role":"employee"}`,
		"If-Match", etag(int(me["contact"].(map[string]any)["version"].(float64))))
	e.expect(409, status, body)

	status, body = e.portal("POST", "/contacts/"+otto+"/disable", "muster", "")
	e.expect(200, status, body)
	status, body = e.portal("GET", "/me", "otto", "")
	e.expect(403, status, body)
	status, body = e.portal("POST", "/contacts/"+otto+"/enable", "muster", "")
	e.expect(200, status, body)
	status, body = e.portal("GET", "/me", "otto", "")
	e.expect(200, status, body)
}

func TestPortalPaymentMethod(t *testing.T) {
	e, _ := setupPortal(t)
	e.addOtto()
	get := func(want any) {
		t.Helper()
		status, method := e.portal("GET", "/payment-method", "muster", "")
		e.expect(200, status, method)
		if len(method) != 1 || method["name"] != want {
			t.Fatalf("unexpected portal payment method: %v", method)
		}
	}
	get(nil)
	status, method := e.do("POST", "/v1/payment-methods", userA, tenantA, `{"name":"Portal-Überweisung"}`)
	e.expect(201, status, method)
	e.staff(204, "PUT", "/payment-method", `{"paymentMethodId":"`+method["id"].(string)+`"}`)
	get("Portal-Überweisung")

	status, denied := e.portal("GET", "/payment-method", "otto", "")
	e.expect(403, status, denied)
	res := e.raw("PUT", "/v1/portal/payment-method", "muster", tenantA, e.customer, "", nil)
	e.expect(405, res.Code, nil)

	ctx := context.Background()
	err := database.WithPortal(ctx, e.app, identity.Principal{Issuer: "dev", Subject: "muster"},
		uuid.MustParse(tenantA), uuid.MustParse(e.customer), func(tx pgx.Tx, _ database.Actor) error {
			var count int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM payment_methods").Scan(&count); err != nil {
				return err
			}
			if count != 1 {
				t.Errorf("expected only the assigned payment method, got %d", count)
			}
			return nil
		})
	if err != nil {
		t.Fatal(err)
	}
	e.staff(204, "PUT", "/payment-method", `{"paymentMethodId":null}`)
	get(nil)
}

func TestPortalIsolation(t *testing.T) {
	e, _ := setupPortal(t)
	ctx := context.Background()
	status, other := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Andere AG"}`)
	e.expect(201, status, other)
	otherID := other["id"].(string)
	status, contact := e.do("POST", "/v1/customers/"+otherID+"/contacts", userA, tenantA, `{"firstName":"A","lastName":"B","email":"a@b.example"}`)
	e.expect(201, status, contact)

	// Fremder Kunde im selben Mandanten und fremder Mandant.
	status, body := e.do("GET", "/v1/portal/me", "muster", tenantA, "", "X-Manduo-Customer", otherID)
	e.expect(403, status, body)
	status, body = e.do("GET", "/v1/portal/me", "muster", tenantB, "", "X-Manduo-Customer", e.customer)
	e.expect(403, status, body)
	status, body = e.do("GET", "/v1/portal/me", "muster", tenantA, "", "X-Manduo-Customer", uuid.Nil.String())
	e.expect(400, status, body)
	status, body = e.portal("POST", "/contacts/"+contact["id"].(string)+"/invitation", "muster", "")
	e.expect(404, status, body)
	// Mitarbeiter des Mandanten haben keinen Portalzugang.
	status, body = e.portal("GET", "/me", userA, "")
	e.expect(403, status, body)

	// RLS ohne WHERE-Bedingungen der Anwendung.
	err := database.WithPortal(ctx, e.app, identity.Principal{Issuer: "dev", Subject: "muster"}, uuid.MustParse(tenantA), uuid.MustParse(e.customer), func(tx pgx.Tx, _ database.Actor) error {
		for table, want := range map[string]int{"customers": 1, "contacts": 1, "invitations": 1, "audit_events": 0} {
			var n int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil || n != want {
				t.Errorf("%s = %d, want %d, err = %v", table, n, want, err)
			}
		}
		_, err := tx.Exec(ctx, `INSERT INTO contacts (tenant_id, customer_id, customer_kind, first_name, last_name) VALUES ($1, $2, 'organization', 'x', 'y')`, tenantA, otherID)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "row-level security") {
		t.Fatalf("insert into foreign customer: %v", err)
	}
}

func TestInvitations(t *testing.T) {
	e, _ := setupPortal(t)
	id := e.staff(201, "POST", "/contacts", `{"firstName":"Otto","lastName":"Otto"}`)["id"].(string)
	path := "/contacts/" + id
	e.staff(422, "POST", path+"/invitation", "")
	e.staff(200, "PUT", path, `{"firstName":"Otto","lastName":"Otto","email":"otto@hma.example"}`, "If-Match", `"1"`)

	invite := func() string {
		return e.staff(201, "POST", path+"/invitation", "", "Idempotency-Key", "same")["token"].(string)
	}
	first := invite()
	second := invite()
	if first == second {
		t.Fatal("token reused")
	}
	e.accept(404, "otto", tenantA, first)
	e.accept(404, "otto", tenantB, second)
	e.accept(404, "otto", tenantA, "falsch")
	if n := e.count(`SELECT count(*) FROM idempotency_keys`); n != 0 {
		t.Fatalf("token stored in %d idempotency keys", n)
	}

	// Eine neue Adresse verwirft die Einladung.
	contacts := e.staff(200, "GET", "/contacts", "")["items"].([]any)
	for _, c := range contacts {
		if c := c.(map[string]any); c["id"] == id {
			e.staff(200, "PUT", path, `{"firstName":"Otto","lastName":"Otto","email":"neu@hma.example"}`, "If-Match", etag(int(c["version"].(float64))))
		}
	}
	e.accept(404, "otto", tenantA, second)

	expired := invite()
	if _, err := e.owner.Exec(context.Background(), `UPDATE invitations SET expires_at = now() - interval '1 second' WHERE closed_at IS NULL`); err != nil {
		t.Fatal(err)
	}
	e.accept(404, "otto", tenantA, expired)

	// Dieselbe Identität kann nicht zweimal zum selben Kunden gehören.
	token := invite()
	e.accept(409, "muster", tenantA, token)

	// Nur eine von mehreren gleichzeitigen Annahmen gelingt.
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for _, user := range []string{"o1", "o2", "o3", "o4"} {
		wg.Go(func() {
			if status, _ := e.do("POST", "/v1/invitations/accept", user, tenantA, `{"token":"`+token+`"}`); status == 200 {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("%d accepted", ok)
	}
	if n := e.count(`SELECT count(*) FROM identities WHERE subject LIKE 'o_'`); n != 1 {
		t.Fatalf("%d identities", n)
	}
	e.staff(409, "POST", path+"/invitation", "")
}

func TestAdminsCannotLockEachOtherOut(t *testing.T) {
	e, muster := setupPortal(t)
	otto := e.addOtto()
	if _, err := e.owner.Exec(context.Background(), `UPDATE contacts SET role = 'admin'`); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Go(func() { e.portal("POST", "/contacts/"+otto+"/disable", "muster", "") })
	wg.Go(func() { e.portal("POST", "/contacts/"+muster+"/disable", "otto", "") })
	wg.Wait()
	if n := e.count(`SELECT count(*) FROM contacts WHERE status = 'active' AND role = 'admin'`); n != 1 {
		t.Fatalf("%d admins left", n)
	}
}

func TestArchive(t *testing.T) {
	e, muster := setupPortal(t)
	e.staff(200, "POST", "/archive", "")
	status, body := e.portal("GET", "/me", "muster", "")
	e.expect(403, status, body)
	e.staff(409, "PUT", "", org, "If-Match", `"2"`)
	e.staff(409, "POST", "/contacts", `{"firstName":"A","lastName":"B"}`)
	e.staff(409, "POST", "/contacts/"+muster+"/disable", "")
	for query, want := range map[string]int{"": 0, "?archived=true": 1} {
		status, body := e.do("GET", "/v1/customers"+query, userA, tenantA, "")
		e.expect(200, status, body)
		if n := len(body["items"].([]any)); n != want {
			t.Errorf("list%s = %d, want %d", query, n, want)
		}
	}
	e.staff(200, "POST", "/restore", "")
	status, body = e.portal("GET", "/me", "muster", "")
	e.expect(200, status, body)
}

func TestPersonPortal(t *testing.T) {
	e := portalEnv{env: setup(t)}
	status, c := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"person","firstName":"Eva","lastName":"Privat","email":"eva@example.com"}`)
	e.expect(201, status, c)
	e.customer = c["id"].(string)
	contact := e.staff(200, "GET", "/contacts", "")["items"].([]any)[0].(map[string]any)
	e.accept(200, "eva", tenantA, e.staff(201, "POST", "/contacts/"+contact["id"].(string)+"/invitation", "")["token"].(string))
	status, body := e.portal("GET", "/me", "eva", "")
	e.expect(200, status, body)
	status, body = e.portal("POST", "/contacts", "eva", `{"firstName":"A","lastName":"B"}`)
	e.expect(409, status, body)
}

func TestPortalInfo(t *testing.T) {
	e := setup(t)
	status, body := e.do("GET", "/v1/portals/benouarets", "", "", "")
	e.expect(200, status, body)
	if body["id"] != tenantA {
		t.Fatalf("tenant: %v", body)
	}
	status, body = e.do("GET", "/v1/portals/unbekannt", "", "", "")
	e.expect(404, status, body)
}
