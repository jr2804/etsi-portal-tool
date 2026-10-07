package mcp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/config"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/portal"
)

// newPermissionsTestDeps builds Deps whose portal client is redirected to a
// test server serving the GetPermissions endpoint with permBody. EnsureSession
// invocations are counted so the auth requirement is verifiable.
func newPermissionsTestDeps(t *testing.T, permBody string, sessions *int) Deps {
	t.Helper()
	t.Setenv(config.EnvHome, t.TempDir())

	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetPermissions", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(permBody))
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
			pc.AuthClient().HTTP.Transport = &rewriteTransport{target: srvURL, parent: http.DefaultTransport}
			return pc, nil
		},
		EnsureSession: func(*portal.Client) error {
			if sessions != nil {
				*sessions++
			}
			return nil
		},
	}
}

// The portal answers GetPermissions with a flat array of SCREAMING_CASE
// capability tokens (verified live: ["CREATE_MEETING"]).
func TestPermissionsToolReturnsTokens(t *testing.T) {
	sessions := 0
	d := newPermissionsTestDeps(t, `["CREATE_MEETING","VIEW_MEETINGS"]`, &sessions)
	tool := toolByName(t, Tools(d), "etsi_permissions")

	out, err := tool.Handler([]byte(`{}`))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	if !strings.Contains(out, `"CREATE_MEETING"`) || !strings.Contains(out, `"VIEW_MEETINGS"`) {
		t.Errorf("output = %s, want the permission tokens", out)
	}
	if sessions != 1 {
		t.Errorf("EnsureSession calls = %d, want 1 (tool requires auth)", sessions)
	}
}

// An empty token list is a valid answer, not an error.
func TestPermissionsToolAcceptsEmptyList(t *testing.T) {
	d := newPermissionsTestDeps(t, `[]`, nil)
	tool := toolByName(t, Tools(d), "etsi_permissions")

	out, err := tool.Handler([]byte(`{}`))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	if strings.TrimSpace(out) != "[]" {
		t.Errorf("output = %s, want []", out)
	}
}

// A response that is not a token array must surface as a tool error, not as a
// silently empty permission list.
func TestPermissionsToolSurfacesShapeChange(t *testing.T) {
	d := newPermissionsTestDeps(t, `{"d":[{"ItemID":1,"CanWrite":true}]}`, nil)
	tool := toolByName(t, Tools(d), "etsi_permissions")

	if _, err := tool.Handler([]byte(`{}`)); err == nil {
		t.Fatal("expected an error for a non-token response shape")
	}
}

// The tool takes no arguments — it reports the whole account's tokens, since
// the endpoint carries no per-meeting information.
func TestPermissionsToolSchemaTakesNoArguments(t *testing.T) {
	d := newPermissionsTestDeps(t, `[]`, nil)
	tool := toolByName(t, Tools(d), "etsi_permissions")

	if req, ok := tool.InputSchema["required"].([]string); ok && len(req) != 0 {
		t.Errorf("schema required = %v, want none", req)
	}
	props, ok := tool.InputSchema["properties"].(map[string]interface{})
	if !ok {
		t.Fatalf("schema properties has type %T, want map[string]interface{}", tool.InputSchema["properties"])
	}
	if len(props) != 0 {
		t.Errorf("schema properties = %v, want none (account-scoped, no filter)", props)
	}
}
