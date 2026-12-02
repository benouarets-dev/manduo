package stalwart

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
)

var errJMAPNotSupported = errors.New("stalwart jmap endpoint not found")

type jmapRequest struct {
	Using       []string `json:"using"`
	MethodCalls [][]any  `json:"methodCalls"`
}

type jmapResponse struct {
	MethodResponses [][]json.RawMessage `json:"methodResponses"`
}

type jmapDomain struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Description    string  `json:"description"`
	Enable         *bool   `json:"enable"`
	MemberTenantID *string `json:"memberTenantId"`
}

type jmapAccount struct {
	ID            string              `json:"id"`
	Type          string              `json:"@type"`
	Name          string              `json:"name"`
	DomainID      string              `json:"domainId"`
	EmailAddress  string              `json:"emailAddress"`
	Emails        []string            `json:"emails"`
	Description   string              `json:"description"`
	Enable        *bool               `json:"enable"`
	Permissions   *accountPermissions `json:"permissions"`
	Quotas        map[string]int64    `json:"quotas"`
	Quota         int64               `json:"quota"`
	UsedDiskQuota int64               `json:"usedDiskQuota"`
	QuotaUsed     int64               `json:"quotaUsed"`
	Credentials   map[string]struct {
		Type string `json:"@type"`
	} `json:"credentials"`
	Aliases json.RawMessage `json:"aliases"`
}

func (a jmapAccount) extractAliases(domainByID map[string]string) []string {
	var entries []json.RawMessage
	if json.Unmarshal(a.Aliases, &entries) != nil {
		var indexed map[string]json.RawMessage
		if json.Unmarshal(a.Aliases, &indexed) != nil {
			return nil
		}
		keys := make([]string, 0, len(indexed))
		for k := range indexed {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			entries = append(entries, indexed[k])
		}
	}
	var out []string
	for _, raw := range entries {
		var s string
		if json.Unmarshal(raw, &s) == nil && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
			continue
		}
		var obj struct {
			Address  string `json:"address"`
			Email    string `json:"email"`
			Name     string `json:"name"`
			DomainID string `json:"domainId"`
			Enable   *bool  `json:"enable"`
		}
		if json.Unmarshal(raw, &obj) == nil && (obj.Enable == nil || *obj.Enable) {
			if domain := domainByID[obj.DomainID]; domain != "" && !strings.Contains(obj.Name, "@") {
				obj.Name += "@" + domain
			}
			for _, c := range []string{obj.Address, obj.Email, obj.Name} {
				if strings.TrimSpace(c) != "" {
					out = append(out, strings.TrimSpace(c))
					break
				}
			}
		}
	}
	return cleanAliases(out)
}

func (a jmapAccount) resolveEmail(domainByID map[string]string) string {
	if e := strings.ToLower(strings.TrimSpace(a.EmailAddress)); strings.Contains(e, "@") {
		return e
	}
	for _, e := range a.Emails {
		e = strings.ToLower(strings.TrimSpace(e))
		if strings.Contains(e, "@") {
			return e
		}
	}
	name := strings.ToLower(strings.TrimSpace(a.Name))
	if strings.Contains(name, "@") {
		return name
	}
	if name != "" && a.DomainID != "" {
		if dom := domainByID[a.DomainID]; dom != "" {
			return name + "@" + dom
		}
	}
	return ""
}

func (a jmapAccount) quotaBytes() int64 {
	if a.Quotas != nil {
		if v := a.Quotas["maxDiskQuota"]; v > 0 {
			return v
		}
		if v := a.Quotas["disk"]; v > 0 {
			return v
		}
	}
	return a.Quota
}

func (a jmapAccount) usedBytes() int64 {
	if a.UsedDiskQuota > 0 {
		return a.UsedDiskQuota
	}
	return a.QuotaUsed
}

func (a jmapAccount) enabled() *bool {
	if a.Permissions != nil {
		active := !a.Permissions.Disabled["authenticate"] && (a.Enable == nil || *a.Enable)
		return &active
	}
	return a.Enable
}

func (a jmapAccount) isMailbox() bool {
	t := strings.ToLower(strings.TrimSpace(a.Type))
	switch t {
	case "", "user", "individual", "mailbox":
		return true
	case "admin", "apikey", "api_key", "oauthclient", "role", "list", "group":
		return false
	default:
		return false
	}
}

type jmapResult struct {
	Name string
	Args json.RawMessage
}

func (c *apiClient) callJMAP(ctx context.Context, methodCalls [][]any, capabilities ...string) (map[string]jmapResult, int, error) {
	payload := jmapRequest{
		Using:       append([]string{"urn:ietf:params:jmap:core", "urn:stalwart:jmap"}, capabilities...),
		MethodCalls: methodCalls,
	}

	var lastStatus int
	paths := []string{"/jmap", "/jmap/"}
	if c.jmapPath != "" {
		paths = []string{c.jmapPath}
	}

	for _, p := range paths {
		status, raw, err := c.do(ctx, http.MethodPost, p, payload)
		if err != nil {
			return nil, 0, err
		}
		lastStatus = status
		if status == http.StatusNotFound || status == http.StatusMethodNotAllowed {
			continue
		}
		if status == http.StatusBadRequest {
			var problem struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(raw, &problem) == nil && problem.Type == "urn:ietf:params:jmap:error:unknownCapability" {
				return nil, status, errJMAPNotSupported
			}
		}
		if status < 200 || status >= 300 {
			return nil, status, fmt.Errorf("Stalwart JMAP antwortete mit HTTP %d", status)
		}
		var resp jmapResponse
		if err := json.Unmarshal(raw, &resp); err != nil {
			return nil, status, fmt.Errorf("Ungültige JMAP-Antwort von Stalwart (HTTP %d)", status)
		}
		byCallID := make(map[string]jmapResult, len(resp.MethodResponses))
		for _, mr := range resp.MethodResponses {
			if len(mr) < 3 {
				continue
			}
			var name, callID string
			_ = json.Unmarshal(mr[0], &name)
			_ = json.Unmarshal(mr[2], &callID)
			byCallID[callID] = jmapResult{Name: name, Args: mr[1]}
		}
		if len(byCallID) == 0 {
			return nil, status, errors.New("Stalwart lieferte keine JMAP-Methodenantwort.")
		}
		c.jmapPath = p
		return byCallID, status, nil
	}

	return nil, lastStatus, errJMAPNotSupported
}

func decodeJMAPResult(res map[string]jmapResult, id, method string, out any) error {
	r := res[id]
	if r.Name == "error" {
		return fmt.Errorf("Stalwart %s: %s", method, extractJMAPError(r.Args))
	}
	if r.Name != method || json.Unmarshal(r.Args, out) != nil {
		return fmt.Errorf("Stalwart lieferte keine gültige Antwort für %s", method)
	}
	return nil
}

func extractJMAPError(args json.RawMessage) string {
	var e struct {
		Type        string `json:"type"`
		Description string `json:"description"`
	}
	if json.Unmarshal(args, &e) == nil {
		if e.Description != "" && e.Type != "" {
			return fmt.Sprintf("%s: %s", e.Type, e.Description)
		}
		if e.Description != "" {
			return e.Description
		}
		if e.Type != "" {
			return e.Type
		}
	}
	return "Unbekannter JMAP-Fehler"
}

func (c *apiClient) testJMAP(ctx context.Context) (int, error) {
	res, status, err := c.callJMAP(ctx, [][]any{
		{"x:Domain/query", map[string]any{"limit": 1}, "t1"},
	})
	if err != nil {
		return status, err
	}
	var query struct {
		IDs []string `json:"ids"`
	}
	if err := decodeJMAPResult(res, "t1", "x:Domain/query", &query); err != nil {
		return status, err
	}
	if query.IDs == nil {
		return status, errors.New("Die Stalwart-Antwort enthält keine Domainliste.")
	}
	return status, nil
}

func (c *apiClient) fetchDirectoryJMAP(ctx context.Context) ([]jmapDomain, []jmapAccount, bool, error) {
	res, _, err := c.callJMAP(ctx, [][]any{
		{"x:Domain/query", map[string]any{"limit": 500, "calculateTotal": true}, "dq"},
		{"x:Domain/get", map[string]any{
			"properties": []string{"id", "name", "description", "enable", "memberTenantId"},
			"#ids": map[string]any{
				"resultOf": "dq",
				"name":     "x:Domain/query",
				"path":     "/ids",
			},
		}, "dg"},
		{"x:Account/query", map[string]any{"limit": 1000, "calculateTotal": true}, "aq"},
		{"x:Account/get", map[string]any{
			"properties": []string{"id", "@type", "name", "domainId", "emailAddress", "description", "quotas", "usedDiskQuota", "aliases", "enable", "permissions"},
			"#ids": map[string]any{
				"resultOf": "aq",
				"name":     "x:Account/query",
				"path":     "/ids",
			},
		}, "ag"},
	})
	if err != nil {
		return nil, nil, false, err
	}

	var domains struct {
		List []jmapDomain `json:"list"`
	}
	var accounts struct {
		List []jmapAccount `json:"list"`
	}
	if err := decodeJMAPResult(res, "dg", "x:Domain/get", &domains); err != nil {
		return nil, nil, false, err
	}
	if err := decodeJMAPResult(res, "ag", "x:Account/get", &accounts); err != nil {
		return nil, nil, false, err
	}
	if domains.List == nil || accounts.List == nil {
		return nil, nil, false, errors.New("Stalwart lieferte ein unvollständiges Verzeichnis.")
	}

	var domainQuery, accountQuery struct{ Total *int }
	complete := decodeJMAPResult(res, "dq", "x:Domain/query", &domainQuery) == nil &&
		decodeJMAPResult(res, "aq", "x:Account/query", &accountQuery) == nil &&
		domainQuery.Total != nil && *domainQuery.Total == len(domains.List) &&
		accountQuery.Total != nil && *accountQuery.Total == len(accounts.List)
	return domains.List, accounts.List, complete, nil
}

type jmapSetResult struct {
	Created map[string]struct {
		ID string `json:"id"`
	} `json:"created"`
	Updated      map[string]json.RawMessage `json:"updated"`
	Destroyed    []string                   `json:"destroyed"`
	NotCreated   map[string]json.RawMessage `json:"notCreated"`
	NotUpdated   map[string]json.RawMessage `json:"notUpdated"`
	NotDestroyed map[string]json.RawMessage `json:"notDestroyed"`
}

func (r jmapSetResult) createdID(id string) (string, error) {
	if denied, ok := r.NotCreated[id]; ok {
		return "", errors.New(extractJMAPError(denied))
	}
	if created := r.Created[id].ID; created != "" {
		return created, nil
	}
	return "", errors.New("Stalwart hat die Anlage nicht bestätigt.")
}

func (c *apiClient) createDomainJMAP(ctx context.Context, name, description string, enabled bool) (string, error) {
	res, _, err := c.callJMAP(ctx, [][]any{
		{"x:Domain/set", map[string]any{
			"create": map[string]any{
				"d1": map[string]any{
					"name":        name,
					"description": description,
					"enable":      enabled,
				},
			},
		}, "ds"},
	})
	if err != nil {
		return "", err
	}
	var out jmapSetResult
	if err := decodeJMAPResult(res, "ds", "x:Domain/set", &out); err != nil {
		return "", err
	}
	return out.createdID("d1")
}

func (c *apiClient) findDomainIDJMAP(ctx context.Context, domainName string) (string, error) {
	res, _, err := c.callJMAP(ctx, [][]any{
		{"x:Domain/query", map[string]any{
			"filter": map[string]any{"name": domainName},
			"limit":  1,
		}, "dq"},
	})
	if err != nil {
		return "", err
	}
	var out struct {
		IDs []string `json:"ids"`
	}
	if err := decodeJMAPResult(res, "dq", "x:Domain/query", &out); err != nil {
		return "", err
	}
	if len(out.IDs) > 0 {
		return out.IDs[0], nil
	}
	return "", nil
}

func (c *apiClient) createMailboxJMAP(ctx context.Context, email, displayName, password string, quotaMB int64, enabled bool) (string, error) {
	localPart, domainName, ok := strings.Cut(email, "@")
	if !ok {
		return "", errors.New("ungültige E-Mail-Adresse")
	}
	domainID, err := c.findDomainIDJMAP(ctx, domainName)
	if err != nil {
		return "", err
	}
	if domainID == "" {
		domainID, err = c.createDomainJMAP(ctx, domainName, "", true)
		if err != nil {
			return "", err
		}
	}
	return c.createMailboxInDomainJMAP(ctx, domainID, localPart, displayName, password, quotaMB, enabled)
}

func (c *apiClient) createMailboxInDomainJMAP(ctx context.Context, domainID, localPart, displayName, password string, quotaMB int64, enabled bool) (string, error) {
	createObj := map[string]any{
		"@type":       "User",
		"name":        localPart,
		"domainId":    domainID,
		"description": displayName,
		"enable":      enabled,
		"quotas": map[string]any{
			"maxDiskQuota": quotaMB * 1024 * 1024,
		},
	}
	if strings.TrimSpace(password) != "" {
		createObj["credentials"] = map[string]any{
			"0": map[string]any{
				"@type":  "Password",
				"secret": password,
			},
		}
	}
	res, _, err := c.callJMAP(ctx, [][]any{
		{"x:Account/set", map[string]any{
			"create": map[string]any{"u1": createObj},
		}, "as"},
	})
	if err != nil {
		return "", err
	}
	var out jmapSetResult
	if err := decodeJMAPResult(res, "as", "x:Account/set", &out); err != nil {
		return "", err
	}
	return out.createdID("u1")
}

func (c *apiClient) updateMailboxJMAP(ctx context.Context, accountID, displayName string, quotaMB int64, enabled bool) error {
	res, _, err := c.callJMAP(ctx, [][]any{
		{"x:Account/set", map[string]any{
			"update": map[string]any{
				accountID: map[string]any{
					"description": displayName,
					"enable":      enabled,
					"quotas": map[string]any{
						"maxDiskQuota": quotaMB * 1024 * 1024,
					},
				},
			},
		}, "au"},
	})
	if err != nil {
		return err
	}
	var out jmapSetResult
	if err := decodeJMAPResult(res, "au", "x:Account/set", &out); err != nil {
		return err
	}
	if denied, ok := out.NotUpdated[accountID]; ok {
		return errors.New(extractJMAPError(denied))
	}
	if _, updated := out.Updated[accountID]; !updated {
		return errors.New("Stalwart hat die Änderung nicht bestätigt.")
	}
	return nil
}

func (c *apiClient) deleteMailboxJMAP(ctx context.Context, accountID string) error {
	return c.deleteJMAPObject(ctx, "x:Account/set", accountID)
}

func (c *apiClient) deleteDomainJMAP(ctx context.Context, domainName string) error {
	domainID, err := c.findDomainIDJMAP(ctx, domainName)
	if err != nil || domainID == "" {
		return err
	}
	return c.deleteJMAPObject(ctx, "x:Domain/set", domainID)
}

func (c *apiClient) deleteJMAPObject(ctx context.Context, method, objectID string) error {
	res, _, err := c.callJMAP(ctx, [][]any{
		{method, map[string]any{"destroy": []string{objectID}}, "delete"},
	})
	if err != nil {
		return err
	}
	var out jmapSetResult
	if err := decodeJMAPResult(res, "delete", method, &out); err != nil {
		return err
	}
	if denied, ok := out.NotDestroyed[objectID]; ok {
		return errors.New(extractJMAPError(denied))
	}
	if !slices.Contains(out.Destroyed, objectID) {
		return errors.New("Stalwart hat das Löschen nicht bestätigt.")
	}
	return nil
}

func (c *apiClient) updateJMAP(ctx context.Context, method, id string, patch map[string]any) error {
	res, _, err := c.callJMAP(ctx, [][]any{{method, map[string]any{"update": map[string]any{id: patch}}, "update"}})
	if err != nil {
		return err
	}
	var out jmapSetResult
	if err := decodeJMAPResult(res, "update", method, &out); err != nil {
		return err
	}
	if _, ok := out.Updated[id]; !ok {
		return ErrMailboxService
	}
	return nil
}
