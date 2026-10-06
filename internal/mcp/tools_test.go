package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/config"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/portal"
)

// rewriteTransport points every portal request at a test server while keeping
// the original URL intact (mirrors the helper in internal/portal tests).
type rewriteTransport struct {
	target *url.URL
	parent http.RoundTripper
}

func (rt *rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	saved := req.URL
	rewritten := *saved
	rewritten.Scheme = rt.target.Scheme
	rewritten.Host = rt.target.Host
	req.URL = &rewritten
	resp, err := rt.parent.RoundTrip(req)
	req.URL = saved
	return resp, err
}

// toolByName finds a tool in the registry by name.
func toolByName(t *testing.T, tools []Tool, name string) Tool {
	t.Helper()
	for _, tl := range tools {
		if tl.Name == name {
			return tl
		}
	}
	t.Fatalf("tool %q not found in registry", name)
	return Tool{}
}

// getMeetingsCapture records what the portal received for GetMeetings.
type getMeetingsCapture struct {
	Tbs             []int
	IncludeChildTbs bool
}

// newMeetingsTestDeps builds Deps whose portal client is redirected to a test
// server capturing the GetMeetings request body. ETSI_PORTAL_TOOL_HOME is
// sandboxed so portal.NewClient never touches the real config dir.
func newMeetingsTestDeps(t *testing.T, cap *getMeetingsCapture) Deps {
	t.Helper()
	t.Setenv(config.EnvHome, t.TempDir())

	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Input struct {
				Tbs             []int `json:"Tbs"`
				IncludeChildTbs bool  `json:"IncludeChildTbs"`
			} `json:"getMeetingsInput"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decoding getMeetingsInput: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		cap.Tbs = req.Input.Tbs
		cap.IncludeChildTbs = req.Input.IncludeChildTbs
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[]`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	srvURL, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parsing test server URL: %v", err)
	}

	return Deps{
		NewClient: func() (*portal.Client, error) {
			pc, err := portal.NewClient("mcp-test")
			if err != nil {
				return nil, err
			}
			// Redirect portal traffic to the test server.
			pc.AuthClient().HTTP.Transport = &rewriteTransport{target: srvURL, parent: http.DefaultTransport}
			return pc, nil
		},
		EnsureSession: func(*portal.Client) error { return nil },
	}
}

// TestMeetingsListSendsTopLevelTbids regression-tests etsi-cxy: the handler
// must resolve tc to top-level TBIDs only and let the server expand
// sub-committees via IncludeChildTbs. Pre-expanding client-side (STQ →
// [275, 634]) alongside IncludeChildTbs double-expanded sub-committees and
// relied on the stale offline registry.
func TestMeetingsListSendsTopLevelTbids(t *testing.T) {
	tests := []struct {
		name         string
		args         string
		wantTbs      []int
		wantChildren bool
	}{
		{
			name:         "recursive true sends parent only with server-side expansion",
			args:         `{"tc":"STQ","recursive":true}`,
			wantTbs:      []int{275},
			wantChildren: true,
		},
		{
			name:         "recursive false sends parent only without expansion",
			args:         `{"tc":"STQ","recursive":false}`,
			wantTbs:      []int{275},
			wantChildren: false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var cap getMeetingsCapture
			tool := toolByName(t, Tools(newMeetingsTestDeps(t, &cap)), "etsi_meetings_list")

			out, err := tool.Handler(json.RawMessage(tc.args))
			if err != nil {
				t.Fatalf("handler: %v", err)
			}
			if out != "null" {
				t.Fatalf("handler output = %q, want %q (nil slice for zero meetings)", out, "null")
			}
			if !reflect.DeepEqual(cap.Tbs, tc.wantTbs) {
				t.Errorf("request Tbs = %v, want %v (client-side pre-expansion must not happen)", cap.Tbs, tc.wantTbs)
			}
			if cap.IncludeChildTbs != tc.wantChildren {
				t.Errorf("request IncludeChildTbs = %v, want %v", cap.IncludeChildTbs, tc.wantChildren)
			}
		})
	}
}
