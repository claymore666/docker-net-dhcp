// Copyright the docker-net-dhcp contributors.
// SPDX-License-Identifier: GPL-3.0-only

//go:build integration

package integration

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/claymore666/docker-net-dhcp/v2/test/integration/harness"
)

// TestStateDirSource_IsSettableAndHoldsTheState checks that `state.source` moves the host side of the state directory (#1484).
func TestStateDirSource_IsSettableAndHoldsTheState(t *testing.T) {
	const stateDest = "/var/lib/net-dhcp"

	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	root := repoRoot(t)
	srcPlugin, err := harness.BuiltPluginDir()
	if err != nil {
		t.Fatal(err)
	}

	// Under the repo, not /tmp: the rootfs copy uses hardlinks, which need one filesystem.
	scratch, err := os.MkdirTemp(root, ".itest-statesource-")
	if err != nil {
		t.Fatalf("scratch dir: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(scratch) })

	// A name of its own per run (#500), lowercase because Docker rejects other references.
	suffix := strings.ToLower(strings.TrimPrefix(filepath.Base(scratch), ".itest-statesource-"))
	pluginRef := "local/dh-itest-statesource-" + suffix + ":1484"

	// The manifest's default is moved to a private directory: the suite plugin writes the real one.
	defaultSource := filepath.Join(scratch, "default")
	setSource := filepath.Join(scratch, "other")
	for _, d := range []string{defaultSource, setSource} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	pkgDir := filepath.Join(scratch, "plugin")
	copyPluginPackage(ctx, t, srcPlugin, pkgDir)
	rewriteStateDirSource(t, filepath.Join(pkgDir, "config.json"), stateDest, defaultSource)

	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer ccancel()
		_, _ = dockerRun(cctx, t, "plugin", "disable", "-f", pluginRef)
		if out, err := dockerRun(cctx, t, "plugin", "rm", "-f", pluginRef); err != nil {
			t.Logf("cleanup: plugin rm %s: %v: %s", pluginRef, err, out)
		}
	})

	if out, err := dockerRun(ctx, t, "plugin", "create", pluginRef, pkgDir); err != nil {
		t.Fatalf("plugin create %s: %v: %s", pluginRef, err, out)
	}
	if out, err := dockerRun(ctx, t, "plugin", "set", pluginRef, "state.source="+setSource); err != nil {
		t.Fatalf("plugin set state.source on a disabled plugin: %v: %s", err, out)
	}
	if out, err := dockerRun(ctx, t, "plugin", "enable", pluginRef); err != nil {
		t.Fatalf("plugin enable %s: %v: %s", pluginRef, err, out)
	}

	// The lease record and its lock are created at every start, before the plugin socket appears.
	for _, f := range []string{"lease-records.jsonl", "lease-records.jsonl.lock"} {
		if _, err := os.Stat(filepath.Join(setSource, f)); err != nil {
			t.Errorf("no %s in the directory state.source was set to: %v", f, err)
		}
	}
	entries, err := os.ReadDir(defaultSource)
	if err != nil {
		t.Fatalf("read %s: %v", defaultSource, err)
	}
	for _, e := range entries {
		t.Errorf("the default source received %s although state.source was set elsewhere", e.Name())
	}

	if out, err := dockerRun(ctx, t, "plugin", "set", pluginRef, "state.source="+defaultSource); err == nil {
		t.Errorf("plugin set succeeded on an enabled plugin; the documented disable step is stale: %s", out)
	}
}
