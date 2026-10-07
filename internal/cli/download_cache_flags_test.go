package cli

import "testing"

// Guards the download-cache contract on the CLI surface: extraction is on by
// default (so the destructive-sounding switch is the opt-out), and the cache is
// bypassed with --overwrite rather than a second, duplicate flag.
func TestDownloadMeetingCacheFlags(t *testing.T) {
	if f := downloadMeetingCmd.Flags().Lookup("no-extract"); f == nil {
		t.Error("--no-extract missing: extraction must be switchable off")
	} else if f.DefValue != "false" {
		t.Errorf("--no-extract default = %q, want false (extraction is on by default)", f.DefValue)
	}
	if f := downloadMeetingCmd.Flags().Lookup("extract"); f != nil {
		t.Error("--extract still exists: extraction is now the default, the opt-out is --no-extract")
	}
	if f := downloadMeetingCmd.Flags().Lookup("overwrite"); f == nil {
		t.Error("--overwrite missing: it is what bypasses the cache")
	}
	if f := downloadMeetingCmd.Flags().Lookup("output"); f == nil {
		t.Error("--output missing: it overrides the cache location")
	}
}

func TestDocumentsDownloadCacheFlags(t *testing.T) {
	for _, name := range []string{"output", "no-extract", "overwrite"} {
		if f := documentsDownloadCmd.Flags().Lookup(name); f == nil {
			t.Errorf("--%s missing on documents download", name)
		}
	}
}
