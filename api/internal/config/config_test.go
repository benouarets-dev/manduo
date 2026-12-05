package config

import "testing"

func TestLoad(t *testing.T) {
	for _, tt := range []struct {
		name, env, auth, listen string
		ok                      bool
	}{
		{"development", "development", "dev", "127.0.0.1:8089", devAuthAvailable},
		{"production refuses dev auth", "production", "dev", "127.0.0.1:8089", false},
		{"unset environment", "", "dev", "127.0.0.1:8089", false},
		{"no auth", "development", "", "127.0.0.1:8089", false},
		{"all interfaces", "development", "dev", ":8089", false},
		{"public address", "development", "dev", "0.0.0.0:8089", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("MANDUO_DATABASE_URL", "postgres://x")
			t.Setenv("MANDUO_ENV", tt.env)
			t.Setenv("MANDUO_AUTH", tt.auth)
			t.Setenv("MANDUO_LISTEN", tt.listen)
			if _, err := Load(); (err == nil) != tt.ok {
				t.Fatalf("err = %v, want ok = %v", err, tt.ok)
			}
		})
	}
}

func TestLoadOpngwManagement(t *testing.T) {
	t.Run("unset returns nil", func(t *testing.T) {
		t.Setenv("MANDUO_OPNGW_CONTROL_URL", "")
		t.Setenv("MANDUO_OPNGW_TENANT_ID", "")
		t.Setenv("MANDUO_OPNGW_REALM_ID", "")
		t.Setenv("MANDUO_OPNGW_MANAGEMENT_TOKEN", "")
		mgmt, err := LoadOpngwManagement()
		if err != nil || mgmt != nil {
			t.Fatalf("expected nil, nil; got %+v, %v", mgmt, err)
		}
	})
	t.Run("partial config fails", func(t *testing.T) {
		t.Setenv("MANDUO_ENV", "development")
		t.Setenv("MANDUO_OPNGW_CONTROL_URL", "http://localhost:3000")
		t.Setenv("MANDUO_OPNGW_TENANT_ID", "")
		t.Setenv("MANDUO_OPNGW_REALM_ID", "")
		t.Setenv("MANDUO_OPNGW_MANAGEMENT_TOKEN", "")
		if _, err := LoadOpngwManagement(); err == nil {
			t.Fatal("expected error for partial management config")
		}
	})
	t.Run("valid development config", func(t *testing.T) {
		t.Setenv("MANDUO_ENV", "development")
		t.Setenv("MANDUO_OPNGW_CONTROL_URL", "http://localhost:3000/")
		t.Setenv("MANDUO_OPNGW_TENANT_ID", "00000000-0000-7000-8000-000000000001")
		t.Setenv("MANDUO_OPNGW_REALM_ID", "00000000-0000-7000-8000-000000000002")
		t.Setenv("MANDUO_OPNGW_MANAGEMENT_TOKEN", "opngw_pat_test")
		t.Setenv("OIDC_ISSUER", "http://localhost:3012")
		mgmt, err := LoadOpngwManagement()
		if err != nil || mgmt == nil || mgmt.ControlURL != "http://localhost:3000" {
			t.Fatalf("unexpected mgmt config: %+v, err=%v", mgmt, err)
		}
	})
}

func TestEnvTreatsDashAsUnset(t *testing.T) {
	t.Setenv("MANDUO_TEST_SECRET", " - ")
	if got := Env("MANDUO_TEST_SECRET"); got != "" {
		t.Fatalf("Env = %q", got)
	}
	t.Setenv("MANDUO_TEST_SECRET", " key ")
	if got := Env("MANDUO_TEST_SECRET"); got != "key" {
		t.Fatalf("Env = %q", got)
	}
}

// opngw setzt die ID des Nutzerverzeichnisses immer; ohne URL, Mandant und Token (oder mit "-")
// bleibt die Management-API trotzdem aus.
func TestOpngwManagementOffWithOnlyRealm(t *testing.T) {
	t.Setenv("MANDUO_OPNGW_CONTROL_URL", "")
	t.Setenv("MANDUO_OPNGW_TENANT_ID", "")
	t.Setenv("MANDUO_OPNGW_REALM_ID", "01a24770-0100-755a-acbf-4a5b35f0d3cc")
	t.Setenv("MANDUO_OPNGW_MANAGEMENT_TOKEN", "-")
	m, err := LoadOpngwManagement()
	if err != nil || m != nil {
		t.Fatalf("LoadOpngwManagement = %+v, %v; want nil, nil", m, err)
	}
}
