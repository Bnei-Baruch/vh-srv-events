package middleware

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// hangingIssuer serves OIDC discovery but never answers on its JWKS endpoint
// (or, with hangDiscovery, on discovery either). It counts JWKS requests.
func hangingIssuer(t *testing.T, hangDiscovery bool) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	release := make(chan struct{})
	var keyFetches atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/openid-configuration" && !hangDiscovery {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issuer":                                server.URL,
				"jwks_uri":                              server.URL + "/keys",
				"id_token_signing_alg_values_supported": []string{"RS256"},
			})
			return
		}
		if r.URL.Path == "/keys" {
			keyFetches.Add(1)
		}
		<-release
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })

	saved := oidcRequestTimeout
	oidcRequestTimeout = 100 * time.Millisecond
	t.Cleanup(func() { oidcRequestTimeout = saved })

	return server, &keyFetches
}

// unsignedToken is a well-formed RS256 JWT for issuer with a bogus signature:
// enough to make the verifier fetch keys for its kid.
func unsignedToken(issuer string) string {
	enc := base64.RawURLEncoding
	header := enc.EncodeToString([]byte(`{"alg":"RS256","kid":"k1","typ":"JWT"}`))
	claims, _ := json.Marshal(map[string]any{"iss": issuer, "sub": "s", "exp": time.Now().Add(time.Hour).Unix()})
	return header + "." + enc.EncodeToString(claims) + "." + enc.EncodeToString([]byte("sig"))
}

// A key fetch that never returns must time out and free its slot, so the next
// Verify fetches again instead of waiting on the stuck one. The Verify context
// has no deadline, as a request's has none in production.
func TestFailoverOIDCTokenVerifier_KeyFetchThatNeverAnswersIsRetried(t *testing.T) {
	server, keyFetches := hangingIssuer(t, false)

	verifier, err := NewFailoverOIDCTokenVerifier(server.URL)
	if err != nil {
		t.Fatalf("NewFailoverOIDCTokenVerifier: %v", err)
	}

	token := unsignedToken(server.URL)
	start := time.Now()
	if _, err := verifier.Verify(context.Background(), token); err == nil {
		t.Fatal("succeeded against an issuer that never answers")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("took %s, want it to give up after about %s", elapsed, oidcRequestTimeout)
	}

	// go-oidc signals the failed fetch done before it frees the slot under its
	// lock, so a Verify landing in that gap shares the failed result instead of
	// fetching. Retry until a second fetch shows up.
	deadline := time.Now().Add(5 * time.Second)
	for keyFetches.Load() < 2 && time.Now().Before(deadline) {
		if _, err := verifier.Verify(context.Background(), token); err == nil {
			t.Fatal("succeeded against an issuer that never answers")
		}
	}
	if got := keyFetches.Load(); got != 2 {
		t.Fatalf("JWKS endpoint saw %d requests, want 2: Verify should fetch keys again after the stuck fetch timed out", got)
	}
}

// Discovery that never answers must fail startup, so LogFatal runs, instead of
// blocking NewFailoverOIDCTokenVerifier forever.
func TestFailoverOIDCTokenVerifier_DiscoveryThatNeverAnswersFails(t *testing.T) {
	server, _ := hangingIssuer(t, true)

	start := time.Now()
	_, err := NewFailoverOIDCTokenVerifier(server.URL)
	if err == nil {
		t.Fatal("succeeded against an issuer that never answers")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("took %s, want it to give up after about %s", elapsed, oidcRequestTimeout)
	}
}
