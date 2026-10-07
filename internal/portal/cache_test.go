package portal

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMeetingDirName(t *testing.T) {
	cases := []struct {
		name      string
		startDate string
		meetingID int
		want      string
	}{
		{"date and id", "2026-09-28 09:00:00", 84544, "2026-09-28-84544"},
		{"date only", "2026-09-28", 84544, "2026-09-28-84544"},
		// A failed meeting lookup must not lose the download.
		{"no date falls back to the id", "", 84544, "84544"},
		{"garbage date falls back to the id", "ONGOING", 84544, "84544"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := meetingDirName(tc.startDate, tc.meetingID); got != tc.want {
				t.Errorf("meetingDirName(%q, %d) = %q, want %q", tc.startDate, tc.meetingID, got, tc.want)
			}
		})
	}
}

func TestCacheNameFor(t *testing.T) {
	if got := cacheNameFor("STQ(26)083009", "344976"); got != "STQ(26)083009" {
		t.Errorf("cacheNameFor with a display UID = %q, want the UID", got)
	}
	if got := cacheNameFor("", "344976"); got != "tdoc_344976" {
		t.Errorf("cacheNameFor without a display UID = %q, want tdoc_344976", got)
	}
}

// A cache hit is either <name>.<ext> (a file) or <name>/ (an extracted archive
// whose .zip was removed). A different document with a longer UID must not
// match by prefix.
func TestFindCachedArtifact(t *testing.T) {
	dir := t.TempDir()

	if _, ok := findCachedArtifact(dir, "STQ(26)083009"); ok {
		t.Error("empty dir reported a cache hit")
	}

	if err := os.WriteFile(filepath.Join(dir, "STQ(26)083009.pdf"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "STQ(26)083010a1.docx"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}

	got, ok := findCachedArtifact(dir, "STQ(26)083009")
	if !ok || filepath.Base(got) != "STQ(26)083009.pdf" {
		t.Errorf("file hit = %q, %v; want STQ(26)083009.pdf", got, ok)
	}

	// A longer UID sharing a numeric prefix must not be mistaken for a hit.
	if _, ok := findCachedArtifact(dir, "STQ(26)083010"); ok {
		t.Error("STQ(26)083010a1.docx was treated as a hit for STQ(26)083010")
	}

	if err := os.MkdirAll(filepath.Join(dir, "STQ(26)083011"), 0755); err != nil {
		t.Fatal(err)
	}
	if got, ok := findCachedArtifact(dir, "STQ(26)083011"); !ok || filepath.Base(got) != "STQ(26)083011" {
		t.Errorf("directory hit = %q, %v; want the extracted folder", got, ok)
	}
}

func TestSniffExt(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"pdf", []byte("%PDF-1.7"), ".pdf"},
		{"zip", []byte{0x50, 0x4b, 0x03, 0x04}, ".zip"},
		{"docx", []byte{0x50, 0x4b, 0x00, 0x00}, ".docx"},
		{"unknown", []byte("hello"), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sniffExt(tc.data); got != tc.want {
				t.Errorf("sniffExt(%q) = %q, want %q", tc.data, got, tc.want)
			}
		})
	}
}

func TestCachePathFor(t *testing.T) {
	dir := filepath.Join("root", "meetings", "2026-09-28-84544")
	want := filepath.Join(dir, "STQ(26)083009.pdf")
	if got := cachePathFor(dir, "STQ(26)083009", ".pdf"); got != want {
		t.Errorf("cachePathFor = %q, want %q", got, want)
	}
}
