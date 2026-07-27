package main

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// TestProbeRunsWithoutCredentials is a smoke/integration test for the probe
// diagnostic. In the default build mode (no embed_lib tag) the SecretSpec
// loader is a stub, so secretspec.LoadETSI returns ErrNotConfigured, which
// makes main() call log.Fatalf → os.Exit(1). We build the binary and assert it
// terminates with a non-zero status, confirming it links and runs the expected
// early-exit path without a live network call.
//
// Skipped under -short to keep the fast test suite free of a go-build spawn.
func TestProbeRunsWithoutCredentials(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping probe build/run smoke test in -short mode")
	}

	bin := filepath.Join(t.TempDir(), "probe")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}

	build := exec.Command("go", "build", "-o", bin, ".")
	build.Dir = "."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build probe failed: %v\n%s", err, out)
	}

	run := exec.Command(bin)
	// No credentials configured → expect non-zero exit (log.Fatalf).
	if err := run.Run(); err == nil {
		t.Error("probe exited 0; expected non-zero (no credentials configured)")
	}
}
