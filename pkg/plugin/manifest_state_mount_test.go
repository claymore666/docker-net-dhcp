// Copyright the docker-net-dhcp contributors.
// SPDX-License-Identifier: GPL-3.0-only

package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The state mount is named and is the one mount whose host source an operator may set (#1484).
func TestStateMountIsTheOnlySettableMount(t *testing.T) {
	for _, name := range pluginManifests {
		b, err := os.ReadFile(filepath.Join("..", "..", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		var m struct {
			Mounts []struct {
				Name        string   `json:"name"`
				Source      string   `json:"source"`
				Destination string   `json:"destination"`
				Settable    []string `json:"settable"`
			} `json:"mounts"`
		}
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}

		found := 0
		for _, mt := range m.Mounts {
			if mt.Destination != manifestStateDir {
				if len(mt.Settable) != 0 || mt.Name == "state" {
					t.Errorf("%s: mount at %s has name %q and settable %v; only the state mount is settable",
						name, mt.Destination, mt.Name, mt.Settable)
				}
				continue
			}
			found++
			if mt.Name != "state" {
				t.Errorf("%s names the state mount %q; `docker plugin set <ref> state.source=` needs \"state\"", name, mt.Name)
			}
			if mt.Source != manifestStateDir {
				t.Errorf("%s defaults the state source to %q, want %q", name, mt.Source, manifestStateDir)
			}
			if !slices.Equal(mt.Settable, []string{"source"}) {
				t.Errorf("%s: state mount settable = %v, want [source]", name, mt.Settable)
			}
		}
		if found != 1 {
			t.Errorf("%s has %d mounts at %s, want 1", name, found, manifestStateDir)
		}
	}
}
