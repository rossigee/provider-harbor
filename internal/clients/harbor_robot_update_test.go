package clients

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestUpdateRobotAppliesPermissions guards the production drift where a
// permissions-only Robot spec change was reported Synced but never reached
// Harbor: UpdateRobot fetched the robot and PUT the unchanged payload back.
func TestUpdateRobotAppliesPermissions(t *testing.T) {
	var putBody []byte

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2.0/robots/42":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"id":42,
				"name":"robot$test-pull",
				"level":"system",
				"description":"old description",
				"permissions":[{"kind":"project","namespace":"project-old","access":[{"action":"pull","resource":"repository"}]}]
			}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/v2.0/robots/42":
			var err error
			putBody, err = io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("reading PUT body: %v", err)
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id":42,"name":"robot$test-pull","level":"system"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c, err := NewHarborClient(&HarborConfig{
		URL:      srv.URL,
		Username: "admin",
		Password: "Harbor12345",
		Insecure: true,
	})
	if err != nil {
		t.Fatalf("NewHarborClient returned error: %v", err)
	}

	desc := "new description"
	status, err := c.UpdateRobot(context.Background(), "42", &RobotSpec{
		Name:        "test-pull",
		Description: &desc,
		Permissions: []RobotPermission{{Namespace: "project-new", Access: []string{"pull"}}},
	})
	if err != nil {
		t.Fatalf("UpdateRobot returned error: %v", err)
	}

	var payload struct {
		Permissions []struct {
			Namespace string `json:"namespace"`
			Access    []struct {
				Action string `json:"action"`
			} `json:"access"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal(putBody, &payload); err != nil {
		t.Fatalf("decoding PUT body %q: %v", string(putBody), err)
	}
	if len(payload.Permissions) != 1 {
		t.Fatalf("PUT permissions = %+v, want exactly one grant", payload.Permissions)
	}
	if got := payload.Permissions[0].Namespace; got != "project-new" {
		t.Errorf("PUT permission namespace = %q, want project-new", got)
	}
	if len(payload.Permissions[0].Access) != 1 || payload.Permissions[0].Access[0].Action != "pull" {
		t.Errorf("PUT permission access = %+v, want pull", payload.Permissions[0].Access)
	}

	if len(status.Permissions) != 1 || status.Permissions[0].Namespace != "project-new" {
		t.Errorf("status permissions = %+v, want project-new", status.Permissions)
	}
}
