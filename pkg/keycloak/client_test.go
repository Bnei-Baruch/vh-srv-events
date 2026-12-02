package keycloak

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gitlab.bbdev.team/vh/vh-srv-events/common"
)

// A Keycloak that accepts the connection and never answers must fail the
// login once requestTimeout passes. Token() logs in on context.Background(),
// so the client timeout is the only bound.
func TestClient_GivesUpOnAKeycloakThatNeverAnswers(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer server.Close()
	defer close(release)

	savedURL, savedTimeout := common.Config.KeycloakServerUrl, requestTimeout
	common.Config.KeycloakServerUrl, requestTimeout = server.URL, 100*time.Millisecond
	t.Cleanup(func() { common.Config.KeycloakServerUrl, requestTimeout = savedURL, savedTimeout })

	c := NewClient()

	start := time.Now()
	_, err := c.Token()

	if err == nil {
		t.Fatal("Token() succeeded against a Keycloak that never answers")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("Token() took %s, want it to give up after about %s", elapsed, requestTimeout)
	}
}
