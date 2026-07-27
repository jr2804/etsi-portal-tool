package main

import (
	"strings"
	"testing"
)

// TestNopCloseReader verifies the embedded nopCloseReader adapter forwards
// reads and reports a nil Close. It is used to wrap an io.Reader into an
// io.ReadCloser for http.NewRequest without a real body closer.
func TestNopCloseReader(t *testing.T) {
	const want = "payload-body"
	r := nopCloseReader{Reader: strings.NewReader(want)}

	got := make([]byte, len(want))
	n, err := r.Read(got)
	if err != nil {
		t.Fatalf("Read returned error: %v", err)
	}
	if n != len(want) {
		t.Errorf("Read returned n=%d, want %d", n, len(want))
	}
	if string(got) != want {
		t.Errorf("Read returned %q, want %q", string(got), want)
	}

	if err := r.Close(); err != nil {
		t.Errorf("Close returned %v, want nil", err)
	}
}
