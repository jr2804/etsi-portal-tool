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

func TestMeetingPermissionsTool(t *testing.T) {
	sessions := 0
	d := newPermissionsTestDeps(t,
		`[{"ItemID":82821,"CanWrite":true,"CanSharepointWrite":false,"SharepointWriteStatus":"Active"}]`,
		&sessions)
	tool := toolByName(t, Tools(d), "etsi_meeting_permissions")

	out, err := tool.Handler([]byte(`{"meeting_id":82821}`))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	if !strings.Contains(out, `"CanWrite":true`) || !strings.Contains(out, `"ItemID":82821`) {
		t.Errorf("output = %s, want permission records from GetPermissions", out)
	}
	if sessions != 1 {
		t.Errorf("EnsureSession calls = %d, want 1 (tool requires auth)", sessions)
	}
}

// Without meeting_id the tool returns the account's records unfiltered.
func TestMeetingPermissionsToolNoFilter(t *testing.T) {
	d := newPermissionsTestDeps(t,
		`[{"ItemID":7,"CanWrite":true},{"ItemID":82821,"CanWrite":false}]`, nil)
	tool := toolByName(t, Tools(d), "etsi_meeting_permissions")

	out, err := tool.Handler([]byte(`{}`))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	if !strings.Contains(out, `"ItemID":7`) || !strings.Contains(out, `"ItemID":82821`) {
		t.Errorf("output = %s, want both records", out)
	}
}

// A meeting_id filter that matches nothing must return an empty list, not an
// error: "no record" is not a denial.
func TestMeetingPermissionsToolFilterNoMatch(t *testing.T) {
	d := newPermissionsTestDeps(t, `[{"ItemID":7,"CanWrite":true}]`, nil)
	tool := toolByName(t, Tools(d), "etsi_meeting_permissions")

	out, err := tool.Handler([]byte(`{"meeting_id":82821}`))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	if strings.TrimSpace(out) != "[]" {
		t.Errorf("output = %s, want []", out)
	}
}

func TestMeetingPermissionsToolSchemaMeetingIDIsOptional(t *testing.T) {
	d := newPermissionsTestDeps(t, `[]`, nil)
	tool := toolByName(t, Tools(d), "etsi_meeting_permissions")

	if req, ok := tool.InputSchema["required"].([]string); ok && len(req) != 0 {
		t.Errorf("schema required = %v, want none (meeting_id is an optional filter)", req)
	}
	props, ok := tool.InputSchema["properties"].(map[string]interface{})
	if !ok {
		t.Fatalf("schema properties has type %T, want map[string]interface{}", tool.InputSchema["properties"])
	}
	if p, ok := props["meeting_id"].(map[string]interface{}); !ok || p["type"] != "integer" {
		t.Errorf("meeting_id property = %v, want integer type", props["meeting_id"])
	}
	if _, isReq := props["meeting_id"].(map[string]interface{})["required"]; isReq {
		t.Errorf("meeting_id property must not carry an inline required key (hoisted by obj())")
	}
}
