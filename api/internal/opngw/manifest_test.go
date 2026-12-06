package opngw

import (
	"os"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestManifestDirectorySchema prüft, dass opngw.yaml genau die Rollen, Gruppen und Profilfelder
// anlegt, die der Sync zuweist: Der Management-Zugang darf sie nicht selbst anlegen.
func TestManifestDirectorySchema(t *testing.T) {
	raw, err := os.ReadFile("../../../opngw.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Resources struct {
			Auth struct {
				Roles []struct {
					Name          string   `yaml:"name"`
					Description   string   `yaml:"description"`
					Kind          string   `yaml:"kind"`
					Permissions   []string `yaml:"permissions"`
					ManageMembers bool     `yaml:"manage_members"`
				} `yaml:"roles"`
				Groups     []string `yaml:"groups"`
				Attributes []struct {
					Key   string `yaml:"key"`
					Label string `yaml:"label"`
					Kind  string `yaml:"kind"`
				} `yaml:"attributes"`
			} `yaml:"auth"`
		} `yaml:"resources"`
	}
	if err := yaml.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	auth := manifest.Resources.Auth

	want := StandardRoles()
	if len(auth.Roles) != len(want) {
		t.Fatalf("opngw.yaml has %d roles, StandardRoles %d", len(auth.Roles), len(want))
	}
	for i, r := range auth.Roles {
		kind := r.Kind
		if kind == "" {
			kind = "organization"
		}
		w := want[i]
		if r.Name != w.Name || r.Description != w.Description || kind != w.Kind ||
			!slices.Equal(r.Permissions, w.Permissions) || r.ManageMembers != w.ManageMembers {
			t.Errorf("role %d: opngw.yaml %+v, StandardRoles %+v", i, r, w)
		}
	}

	if !slices.Equal(auth.Groups, StandardGroups()) {
		t.Errorf("groups: opngw.yaml %v, StandardGroups %v", auth.Groups, StandardGroups())
	}

	wantAttrs := StandardAttributes()
	if len(auth.Attributes) != len(wantAttrs) {
		t.Fatalf("opngw.yaml has %d attributes, StandardAttributes %d", len(auth.Attributes), len(wantAttrs))
	}
	for i, a := range auth.Attributes {
		kind := a.Kind
		if kind == "" {
			kind = "text"
		}
		w := wantAttrs[i]
		if a.Key != w.Key || a.Label != w.Label || kind != w.Kind {
			t.Errorf("attribute %d: opngw.yaml %+v, StandardAttributes %+v", i, a, w)
		}
	}
}
