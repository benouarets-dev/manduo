package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benouarets-dev/manduo/api/internal/jobs"
	"github.com/benouarets-dev/manduo/api/internal/opngw"
)

type fakeOpngwControl struct {
	mu               sync.Mutex
	token            string
	tenantID         uuid.UUID
	realmID          uuid.UUID
	orgs             map[uuid.UUID]opngw.Organization
	roles            map[uuid.UUID]opngw.Role
	groups           map[string]bool
	attributes       map[string]opngw.Attribute
	orgMembers       map[uuid.UUID]map[uuid.UUID][]uuid.UUID
	userGroups       map[uuid.UUID][]string
	userAttributes   map[uuid.UUID]map[string]any
	forbidSchemaEdit bool
	forbidAttributes bool
	failNext         bool
	puts             int
	posts            int
}

func newFakeOpngwControl() *fakeOpngwControl {
	return &fakeOpngwControl{
		token:          "opngw_pat_test_secret",
		tenantID:       uuid.New(),
		realmID:        uuid.New(),
		orgs:           map[uuid.UUID]opngw.Organization{},
		roles:          map[uuid.UUID]opngw.Role{},
		groups:         map[string]bool{},
		attributes:     map[string]opngw.Attribute{},
		orgMembers:     map[uuid.UUID]map[uuid.UUID][]uuid.UUID{},
		userGroups:     map[uuid.UUID][]string{},
		userAttributes: map[uuid.UUID]map[string]any{},
	}
}

func (f *fakeOpngwControl) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+f.token {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	realmBase := "/api/v1/tenants/" + f.tenantID.String() + "/realms/" + f.realmID.String()
	if !strings.HasPrefix(r.URL.Path, realmBase+"/") {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failNext {
		f.failNext = false
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":"temporary"}`))
		return
	}

	sub := strings.TrimPrefix(r.URL.Path, realmBase)
	w.Header().Set("Content-Type", "application/json")
	switch {
	case sub == "/organizations" && r.Method == http.MethodGet:
		q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
		list := []opngw.Organization{}
		for _, o := range f.orgs {
			if q == "" || strings.Contains(strings.ToLower(o.Name), q) {
				list = append(list, o)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"organizations": list, "total": len(list)})
	case sub == "/organizations" && r.Method == http.MethodPost:
		f.posts++
		var in struct {
			Name     string `json:"name"`
			Disabled bool   `json:"disabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		for _, existing := range f.orgs {
			if strings.EqualFold(existing.Name, strings.TrimSpace(in.Name)) {
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"error":"duplicate"}`))
				return
			}
		}
		org := opngw.Organization{
			ID:        uuid.New(),
			RealmID:   f.realmID,
			Name:      strings.TrimSpace(in.Name),
			CreatedAt: time.Now().UTC(),
		}
		f.orgs[org.ID] = org
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(org)
	case strings.HasPrefix(sub, "/organizations/") && strings.Contains(sub, "/members/") && r.Method == http.MethodPut:
		parts := strings.Split(strings.TrimPrefix(sub, "/organizations/"), "/")
		if len(parts) != 3 || parts[1] != "members" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		orgID, err1 := uuid.Parse(parts[0])
		userID, err2 := uuid.Parse(parts[2])
		if err1 != nil || err2 != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var in struct {
			Roles []uuid.UUID `json:"roles"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if f.orgMembers[orgID] == nil {
			f.orgMembers[orgID] = map[uuid.UUID][]uuid.UUID{}
		}
		f.orgMembers[orgID][userID] = in.Roles
		w.WriteHeader(http.StatusNoContent)
	case strings.HasPrefix(sub, "/organizations/") && r.Method == http.MethodPut:
		f.puts++
		id, err := uuid.Parse(strings.TrimPrefix(sub, "/organizations/"))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		org, ok := f.orgs[id]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var in struct {
			Name     string `json:"name"`
			Disabled bool   `json:"disabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		org.Name = strings.TrimSpace(in.Name)
		f.orgs[id] = org
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(org)
	case sub == "/roles" && r.Method == http.MethodGet:
		list := []opngw.Role{}
		for _, role := range f.roles {
			list = append(list, role)
		}
		_ = json.NewEncoder(w).Encode(list)
	case sub == "/roles" && r.Method == http.MethodPost:
		if f.forbidSchemaEdit {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		var in opngw.RoleInput
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		role := opngw.Role{
			ID:            uuid.New(),
			RealmID:       f.realmID,
			Name:          in.Name,
			Description:   in.Description,
			Kind:          in.Kind,
			Permissions:   in.Permissions,
			ManageMembers: in.ManageMembers,
		}
		f.roles[role.ID] = role
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(role)
	case sub == "/groups" && r.Method == http.MethodGet:
		list := []string{}
		for g := range f.groups {
			list = append(list, g)
		}
		slices.Sort(list)
		_ = json.NewEncoder(w).Encode(list)
	case sub == "/groups" && r.Method == http.MethodPost:
		if f.forbidSchemaEdit {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		var in struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.groups[in.Name] = true
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(in.Name)
	case strings.HasPrefix(sub, "/attributes") && f.forbidAttributes:
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"management_access_scope"}`))
	case sub == "/attributes" && r.Method == http.MethodGet:
		list := []opngw.Attribute{}
		for _, a := range f.attributes {
			list = append(list, a)
		}
		_ = json.NewEncoder(w).Encode(list)
	case strings.HasPrefix(sub, "/attributes/") && r.Method == http.MethodPut:
		if f.forbidSchemaEdit {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		key := strings.TrimPrefix(sub, "/attributes/")
		var in struct {
			Label string `json:"label"`
			Kind  string `json:"kind"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		attr := opngw.Attribute{Key: key, Label: in.Label, Kind: in.Kind}
		f.attributes[key] = attr
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(attr)
	case strings.HasPrefix(sub, "/users/") && strings.HasSuffix(sub, "/groups") && r.Method == http.MethodPut:
		raw := strings.TrimSuffix(strings.TrimPrefix(sub, "/users/"), "/groups")
		userID, err := uuid.Parse(raw)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var in struct {
			Groups []string `json:"groups"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.userGroups[userID] = in.Groups
		w.WriteHeader(http.StatusNoContent)
	case strings.HasPrefix(sub, "/users/") && strings.HasSuffix(sub, "/attributes") && r.Method == http.MethodPut:
		raw := strings.TrimSuffix(strings.TrimPrefix(sub, "/users/"), "/attributes")
		userID, err := uuid.Parse(raw)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var in map[string]any
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.userAttributes[userID] = in
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func TestOpngwOrganizationAutoProvisioningViaOutbox(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	const issuer = "https://id.manduo.example"

	ctrl := newFakeOpngwControl()
	srv := httptest.NewServer(ctrl)
	defer srv.Close()

	client, err := opngw.NewClient(srv.URL, ctrl.tenantID, ctrl.realmID, ctrl.token, "")
	if err != nil {
		t.Fatal(err)
	}
	worker := jobs.Worker{Pool: e.app}
	worker.Register(opngw.JobKindSyncOrg, opngw.SyncHandler(client, issuer, nil))

	// 1. Vor dem Sync ist tenantA nicht verknüpft und hat keinen offenen Job.
	st, statusBody := e.do("GET", "/v1/tenant/opngw-organization", userA, tenantA, "")
	e.expect(200, st, statusBody)
	if statusBody["linked"].(bool) || statusBody["pendingSync"].(bool) {
		t.Fatalf("unexpected initial status: %+v", statusBody)
	}

	// 2. Sync per API anstoßen (idempotent dedupliziert solange pending).
	st, queued1 := e.do("POST", "/v1/tenant/opngw-organization/sync", userA, tenantA, "")
	e.expect(202, st, queued1)
	st, queued2 := e.do("POST", "/v1/tenant/opngw-organization/sync", userA, tenantA, "")
	e.expect(202, st, queued2)
	if queued1["jobId"] != queued2["jobId"] {
		t.Fatalf("expected deduplicated job id, got %v vs %v", queued1["jobId"], queued2["jobId"])
	}
	st, statusBody = e.do("GET", "/v1/tenant/opngw-organization", userA, tenantA, "")
	e.expect(200, st, statusBody)
	if !statusBody["pendingSync"].(bool) {
		t.Fatalf("expected pendingSync=true, got %+v", statusBody)
	}

	// 3. Worker legt die Firma "Benouarets DigITal" in opngw an und speichert die ID am Mandanten.
	if worked, err := worker.Once(ctx); err != nil || !worked {
		t.Fatalf("worker.Once tenantA: worked=%t err=%v", worked, err)
	}
	st, statusBody = e.do("GET", "/v1/tenant/opngw-organization", userA, tenantA, "")
	e.expect(200, st, statusBody)
	if !statusBody["linked"].(bool) || statusBody["pendingSync"].(bool) || statusBody["issuer"] != issuer {
		t.Fatalf("expected linked status after worker run: %+v", statusBody)
	}
	orgIDA := statusBody["organizationId"].(string)

	// Portal-Metadaten liefern die neu angelegte opngw-Organisations-ID; tenantB bleibt unberührt.
	st, portal := e.do("GET", "/v1/portals/benouarets", "", "", "")
	e.expect(200, st, portal)
	if portal["organizationId"] != orgIDA {
		t.Fatalf("portal metadata missing organizationId: %+v", portal)
	}
	st, statusB := e.do("GET", "/v1/tenant/opngw-organization", userB, tenantB, "")
	e.expect(200, st, statusB)
	if statusB["linked"].(bool) {
		t.Fatalf("tenantB must not be linked when syncing tenantA: %+v", statusB)
	}

	// 4. Umbenennung von tenantA synchronisiert per PUT gegen dieselbe opngw-Organization.
	if _, err := e.owner.Exec(ctx, `UPDATE tenants SET name = 'Benouarets DigITal GmbH' WHERE id = $1`, tenantA); err != nil {
		t.Fatal(err)
	}
	st, _ = e.do("POST", "/v1/tenant/opngw-organization/sync", userA, tenantA, "")
	e.expect(202, st, nil)
	if worked, err := worker.Once(ctx); err != nil || !worked {
		t.Fatalf("worker.Once rename: worked=%t err=%v", worked, err)
	}
	ctrl.mu.Lock()
	renamed := ctrl.orgs[uuid.MustParse(orgIDA)]
	puts := ctrl.puts
	ctrl.mu.Unlock()
	if renamed.Name != "Benouarets DigITal GmbH" || puts != 1 {
		t.Fatalf("expected PUT rename in opngw, got name=%q puts=%d", renamed.Name, puts)
	}

	// 5. Idempotenz bei bereits vorhandener Firma in opngw (409 Conflict) + Retry nach 503 für tenantB.
	preexisting := opngw.Organization{
		ID:        uuid.New(),
		RealmID:   ctrl.realmID,
		Name:      "HMA Bau",
		CreatedAt: time.Now().UTC(),
	}
	ctrl.mu.Lock()
	ctrl.orgs[preexisting.ID] = preexisting
	ctrl.failNext = true
	ctrl.mu.Unlock()

	st, queuedB := e.do("POST", "/v1/tenant/opngw-organization/sync", userB, tenantB, "")
	e.expect(202, st, queuedB)
	if worked, err := worker.Once(ctx); err != nil || !worked {
		t.Fatalf("worker.Once tenantB 503: worked=%t err=%v", worked, err)
	}
	st, statusB = e.do("GET", "/v1/tenant/opngw-organization", userB, tenantB, "")
	e.expect(200, st, statusB)
	if statusB["linked"].(bool) || !statusB["pendingSync"].(bool) {
		t.Fatalf("expected tenantB retry pending after 503: %+v", statusB)
	}
	if _, err := e.owner.Exec(ctx, `UPDATE outbox_jobs SET next_attempt_at = now() - interval '1 second' WHERE tenant_id = $1`, tenantB); err != nil {
		t.Fatal(err)
	}
	if worked, err := worker.Once(ctx); err != nil || !worked {
		t.Fatalf("worker.Once tenantB retry: worked=%t err=%v", worked, err)
	}
	st, statusB = e.do("GET", "/v1/tenant/opngw-organization", userB, tenantB, "")
	e.expect(200, st, statusB)
	if !statusB["linked"].(bool) || statusB["organizationId"] != preexisting.ID.String() {
		t.Fatalf("expected tenantB to adopt preexisting opngw org %s, got %+v", preexisting.ID, statusB)
	}

	// 6. Schutz gegen Überschreiben eines fremden Issuers.
	otherIssuerWorker := jobs.Worker{Pool: e.app}
	otherIssuerWorker.Register(opngw.JobKindSyncOrg, opngw.SyncHandler(client, "https://other.manduo.example", nil))
	st, _ = e.do("POST", "/v1/tenant/opngw-organization/sync", userA, tenantA, "")
	e.expect(202, st, nil)
	if worked, err := otherIssuerWorker.Once(ctx); err != nil || !worked {
		t.Fatalf("worker.Once issuer mismatch: worked=%t err=%v", worked, err)
	}
	st, statusBody = e.do("GET", "/v1/tenant/opngw-organization", userA, tenantA, "")
	e.expect(200, st, statusBody)
	if statusBody["issuer"] != issuer || statusBody["organizationId"] != orgIDA {
		t.Fatalf("issuer mismatch must not overwrite existing tenant binding: %+v", statusBody)
	}
}

func TestOpngwDirectoryRolesGroupsAttributesAndMembersSync(t *testing.T) {
	p, _ := setupPortal(t)
	ctx := context.Background()
	const issuer = "https://id.manduo.example"

	staffSub := uuid.New()
	portalSub := uuid.New()
	// Verifizierte OIDC-Identitäten für Admin (Staff) und Muster (Portalkontakt Admin+Approver).
	if _, err := p.owner.Exec(ctx, `
INSERT INTO identities (issuer, subject, user_id)
SELECT $1, $2, user_id FROM identities WHERE issuer = 'dev' AND subject = $3`,
		issuer, staffSub.String(), userA); err != nil {
		t.Fatal(err)
	}
	if _, err := p.owner.Exec(ctx, `
INSERT INTO identities (issuer, subject, user_id)
SELECT $1, $2, user_id FROM identities WHERE issuer = 'dev' AND subject = 'muster'`,
		issuer, portalSub.String()); err != nil {
		t.Fatal(err)
	}

	ctrl := newFakeOpngwControl()
	srv := httptest.NewServer(ctrl)
	defer srv.Close()

	client, err := opngw.NewClient(srv.URL, ctrl.tenantID, ctrl.realmID, ctrl.token, "")
	if err != nil {
		t.Fatal(err)
	}
	worker := jobs.Worker{Pool: p.app}
	worker.Register(opngw.JobKindSyncOrg, opngw.SyncHandler(client, issuer, nil))

	st, _ := p.do("POST", "/v1/tenant/opngw-organization/sync", userA, tenantA, "")
	p.expect(202, st, nil)
	if worked, err := worker.Once(ctx); err != nil || !worked {
		t.Fatalf("worker.Once full directory sync: worked=%t err=%v", worked, err)
	}

	st, statusBody := p.do("GET", "/v1/tenant/opngw-organization", userA, tenantA, "")
	p.expect(200, st, statusBody)
	orgID := uuid.MustParse(statusBody["organizationId"].(string))

	ctrl.mu.Lock()
	defer ctrl.mu.Unlock()

	if len(ctrl.roles) != len(opngw.StandardRoles()) {
		t.Fatalf("expected %d standard roles created, got %d", len(opngw.StandardRoles()), len(ctrl.roles))
	}
	if !ctrl.groups["manduo-staff"] || !ctrl.groups["manduo-portal"] || ctrl.groups["manduo-tenant-benouarets"] {
		t.Fatalf("missing expected groups: %+v", ctrl.groups)
	}
	if len(ctrl.attributes) != len(opngw.StandardAttributes()) {
		t.Fatalf("expected %d attributes created, got %d", len(opngw.StandardAttributes()), len(ctrl.attributes))
	}

	roleNames := func(ids []uuid.UUID) []string {
		out := make([]string, 0, len(ids))
		for _, id := range ids {
			out = append(out, ctrl.roles[id].Name)
		}
		slices.Sort(out)
		return out
	}

	staffRoles := roleNames(ctrl.orgMembers[orgID][staffSub])
	if !slices.Equal(staffRoles, []string{"owner"}) {
		t.Fatalf("unexpected staff org roles: %v", staffRoles)
	}
	portalRoles := roleNames(ctrl.orgMembers[orgID][portalSub])
	if !slices.Equal(portalRoles, []string{"portal-admin", "portal-approver"}) {
		t.Fatalf("unexpected portal org roles: %v", portalRoles)
	}

	if !slices.Contains(ctrl.userGroups[staffSub], "manduo-staff") || !slices.Contains(ctrl.userGroups[staffSub], "manduo-owner") {
		t.Fatalf("unexpected staff groups: %v", ctrl.userGroups[staffSub])
	}
	if !slices.Contains(ctrl.userGroups[portalSub], "manduo-portal") || !slices.Contains(ctrl.userGroups[portalSub], "manduo-approver") {
		t.Fatalf("unexpected portal groups: %v", ctrl.userGroups[portalSub])
	}

	if ctrl.userAttributes[staffSub]["manduo-kind"] != "staff" || ctrl.userAttributes[staffSub]["manduo-role"] != "owner" {
		t.Fatalf("unexpected staff attributes: %+v", ctrl.userAttributes[staffSub])
	}
	if ctrl.userAttributes[portalSub]["manduo-kind"] != "portal" || ctrl.userAttributes[portalSub]["manduo-approver"] != true ||
		ctrl.userAttributes[portalSub]["manduo-customer-name"] != "HMA Bau GmbH" {
		t.Fatalf("unexpected portal attributes: %+v", ctrl.userAttributes[portalSub])
	}
}

func TestOpngwDirectorySyncGracefulWhenSchemaForbidden(t *testing.T) {
	p, _ := setupPortal(t)
	ctx := context.Background()
	const issuer = "https://id.manduo.example"

	staffSub := uuid.New()
	if _, err := p.owner.Exec(ctx, `
INSERT INTO identities (issuer, subject, user_id)
SELECT $1, $2, user_id FROM identities WHERE issuer = 'dev' AND subject = $3`,
		issuer, staffSub.String(), userA); err != nil {
		t.Fatal(err)
	}

	// Simuliert ein PAT mit people:manage (ohne MembersManage): Schema-Anlage liefert 403,
	// aber Organization-Anlage und Mitgliedschaften laufen trotzdem erfolgreich durch.
	ctrl := newFakeOpngwControl()
	ctrl.forbidSchemaEdit = true
	srv := httptest.NewServer(ctrl)
	defer srv.Close()

	client, err := opngw.NewClient(srv.URL, ctrl.tenantID, ctrl.realmID, ctrl.token, "")
	if err != nil {
		t.Fatal(err)
	}
	worker := jobs.Worker{Pool: p.app}
	worker.Register(opngw.JobKindSyncOrg, opngw.SyncHandler(client, issuer, nil))

	st, _ := p.do("POST", "/v1/tenant/opngw-organization/sync", userA, tenantA, "")
	p.expect(202, st, nil)
	if worked, err := worker.Once(ctx); err != nil || !worked {
		t.Fatalf("worker.Once with 403 schema edit: worked=%t err=%v", worked, err)
	}

	st, statusBody := p.do("GET", "/v1/tenant/opngw-organization", userA, tenantA, "")
	p.expect(200, st, statusBody)
	orgID := uuid.MustParse(statusBody["organizationId"].(string))

	ctrl.mu.Lock()
	defer ctrl.mu.Unlock()
	if _, ok := ctrl.orgMembers[orgID][staffSub]; !ok {
		t.Fatalf("expected staff user added as organization member even without schema rights")
	}
}

func TestOpngwDirectorySyncWithoutAttributeAccess(t *testing.T) {
	p, _ := setupPortal(t)
	ctx := context.Background()
	const issuer = "https://id.manduo.example"

	staffSub := uuid.New()
	if _, err := p.owner.Exec(ctx, `
INSERT INTO identities (issuer, subject, user_id)
SELECT $1, $2, user_id FROM identities WHERE issuer = 'dev' AND subject = $3`,
		issuer, staffSub.String(), userA); err != nil {
		t.Fatal(err)
	}

	// Der Management-Zugang einer Anwendung (kind: management_access) erreicht die Profilfelder
	// nicht: Bootstrap und Sync laufen ohne sie durch.
	ctrl := newFakeOpngwControl()
	ctrl.forbidAttributes = true
	srv := httptest.NewServer(ctrl)
	defer srv.Close()

	client, err := opngw.NewClient(srv.URL, ctrl.tenantID, ctrl.realmID, ctrl.token, "")
	if err != nil {
		t.Fatal(err)
	}
	schema, _, err := opngw.Bootstrap(ctx, client, p.app, nil)
	if err != nil {
		t.Fatalf("bootstrap without attribute access: %v", err)
	}
	if len(schema.MissingAttributes) != len(opngw.StandardAttributes()) || len(schema.MissingRoles) != 0 {
		t.Fatalf("unexpected schema: missing roles %v, missing attributes %v", schema.MissingRoles, schema.MissingAttributes)
	}

	worker := jobs.Worker{Pool: p.app}
	worker.Register(opngw.JobKindSyncOrg, opngw.SyncHandler(client, issuer, nil))
	st, _ := p.do("POST", "/v1/tenant/opngw-organization/sync", userA, tenantA, "")
	p.expect(202, st, nil)
	for {
		worked, err := worker.Once(ctx)
		if err != nil {
			t.Fatalf("worker.Once without attribute access: %v", err)
		}
		if !worked {
			break
		}
	}

	st, statusBody := p.do("GET", "/v1/tenant/opngw-organization", userA, tenantA, "")
	p.expect(200, st, statusBody)
	orgID := uuid.MustParse(statusBody["organizationId"].(string))

	ctrl.mu.Lock()
	defer ctrl.mu.Unlock()
	if _, ok := ctrl.orgMembers[orgID][staffSub]; !ok {
		t.Fatalf("expected staff user added as organization member without attribute access")
	}
}

func TestOpngwAutoReconcileUnlinkedTenants(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	const issuer = "https://id.manduo.example"

	ctrl := newFakeOpngwControl()
	srv := httptest.NewServer(ctrl)
	defer srv.Close()

	client, err := opngw.NewClient(srv.URL, ctrl.tenantID, ctrl.realmID, ctrl.token, "")
	if err != nil {
		t.Fatal(err)
	}
	worker := jobs.Worker{Pool: e.app}
	worker.Register(opngw.JobKindSyncOrg, opngw.SyncHandler(client, issuer, nil))

	queued, err := opngw.EnqueueMissing(ctx, e.app)
	if err != nil || queued != 2 {
		t.Fatalf("expected 2 unlinked tenants queued, got queued=%d err=%v", queued, err)
	}
	queued, err = opngw.EnqueueMissing(ctx, e.app)
	if err != nil || queued != 0 {
		t.Fatalf("expected 0 duplicates while pending, got queued=%d err=%v", queued, err)
	}
	for i := range 2 {
		if worked, err := worker.Once(ctx); err != nil || !worked {
			t.Fatalf("worker.Once #%d: worked=%t err=%v", i+1, worked, err)
		}
	}
	if worked, err := worker.Once(ctx); err != nil || worked {
		t.Fatalf("expected idle queue after 2 tenants, got worked=%t err=%v", worked, err)
	}
	queued, err = opngw.EnqueueMissing(ctx, e.app)
	if err != nil || queued != 0 {
		t.Fatalf("expected 0 unlinked tenants after sync, got queued=%d err=%v", queued, err)
	}
	ctrl.mu.Lock()
	names := map[string]bool{}
	for _, org := range ctrl.orgs {
		names[org.Name] = true
	}
	ctrl.mu.Unlock()
	if !names["Benouarets DigITal"] || !names["HMA Bau"] {
		t.Fatalf("expected both tenants created in opngw, got %+v", names)
	}
}

func TestOpngwZeroHandsBootstrapOnFirstStartup(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	const issuer = "https://id.manduo.example"

	staffSub := uuid.New()
	if _, err := e.owner.Exec(ctx, `
INSERT INTO identities (issuer, subject, user_id)
SELECT $1, $2, user_id FROM identities WHERE issuer = 'dev' AND subject = $3`,
		issuer, staffSub.String(), userA); err != nil {
		t.Fatal(err)
	}

	ctrl := newFakeOpngwControl()
	srv := httptest.NewServer(ctrl)
	defer srv.Close()

	client, err := opngw.NewClient(srv.URL, ctrl.tenantID, ctrl.realmID, ctrl.token, "")
	if err != nil {
		t.Fatal(err)
	}
	worker := jobs.Worker{Pool: e.app}
	worker.Register(opngw.JobKindSyncOrg, opngw.SyncHandler(client, issuer, nil))

	// Erster Start: Bootstrap legt sofort alle Rollen, Standardgruppen + Mandantengruppen & Profilfelder an
	// und reiht beide Mandanten in outbox_jobs ein.
	schema, queued, err := opngw.Bootstrap(ctx, client, e.app, nil)
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	if !schema.Complete() || !schema.Changed() || queued != 2 {
		t.Fatalf("expected complete+changed bootstrap with 2 queued tenants, got complete=%t changed=%t queued=%d",
			schema.Complete(), schema.Changed(), queued)
	}
	if schema.Groups["manduo-tenant-benouarets"] || len(schema.Groups) != len(opngw.StandardGroups()) {
		t.Fatalf("expected only the standard groups, no group per tenant: %+v", schema.Groups)
	}

	// Worker verarbeitet beide Jobs.
	for i := range 2 {
		if worked, err := worker.Once(ctx); err != nil || !worked {
			t.Fatalf("worker.Once #%d: worked=%t err=%v", i+1, worked, err)
		}
	}

	// Zweiter Start ist vollständig idempotent: nichts neu angelegt, 0 neue Jobs.
	schema2, queued2, err := opngw.Bootstrap(ctx, client, e.app, nil)
	if err != nil {
		t.Fatalf("Bootstrap second run: %v", err)
	}
	if !schema2.Complete() || schema2.Changed() || queued2 != 0 {
		t.Fatalf("expected idempotent second bootstrap, got complete=%t changed=%t queued=%d",
			schema2.Complete(), schema2.Changed(), queued2)
	}
}
