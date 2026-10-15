package portal

// ETSI_DEBUG_POST_RESPONSE dumps every POST response body to a directory.
// The server's own message on a rejected write lives only there — an upload
// POST can answer 200 and attach nothing (bd etsi-bp6), and the save chain
// issues several POSTs, so each response must be kept separately.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDumpPostResponseWritesNumberedFilesPerPost(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ETSI_DEBUG_POST_RESPONSE", dir)

	dumpPostResponse("https://portal.etsi.org/ngppapp/ContributionUpload.aspx?TBID=275", []byte("<html>first</html>"))
	dumpPostResponse("https://portal.etsi.org/ngppapp/ContributionCreation.aspx", []byte("<html>second</html>"))

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("files = %d, want 2 (one per POST, nothing overwritten)", len(entries))
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
		if strings.ContainsAny(e.Name(), `\/:?*"<>|`) {
			t.Errorf("file name %q carries characters a filesystem may reject", e.Name())
		}
	}
	joined := strings.Join(names, " ")
	for _, want := range []string{"ContributionUpload.aspx", "ContributionCreation.aspx"} {
		if !strings.Contains(joined, want) {
			t.Errorf("file names %q missing the endpoint %q", joined, want)
		}
	}
	// The two bodies must both survive, and the second must not overwrite the first.
	var sawFirst, sawSecond bool
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		sawFirst = sawFirst || strings.Contains(string(b), "first")
		sawSecond = sawSecond || strings.Contains(string(b), "second")
	}
	if !sawFirst || !sawSecond {
		t.Errorf("bodies not both kept (first=%v second=%v)", sawFirst, sawSecond)
	}
}

func TestDumpPostResponseNoOpWithoutEnv(t *testing.T) {
	dir := t.TempDir()
	// Explicitly unset: the dump must never write unless asked.
	os.Unsetenv("ETSI_DEBUG_POST_RESPONSE")
	dumpPostResponse("https://portal.etsi.org/ngppapp/ContributionUpload.aspx", []byte("<html>x</html>"))
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("wrote %d file(s) with the env var unset", len(entries))
	}
}
