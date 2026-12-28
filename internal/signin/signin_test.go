package signin

import (
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
)

func TestTheMethodIsReadAndTheBodyPutBack(t *testing.T) {
	long := `{"jsonrpc":"2.0","method":"initialize","params":{"pad":"` + strings.Repeat("x", maxPeek) + `"}}`

	for _, c := range []struct {
		name   string
		header string
		body   string
		method string
	}{
		{"the header", "server/discover", `{"method":"initialize"}`, "server/discover"},
		{"the body", "", `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, "initialize"},
		{"no method", "", `{"jsonrpc":"2.0","id":1,"result":{}}`, ""},
		{"no JSON", "", "method=initialize", ""},
		{"an empty body", "", "", ""},
		// past maxPeek the method is not looked for, the body still reaches the handler whole
		{"a body past the peek", "", long, ""},
	} {
		r := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(c.body))
		if c.header != "" {
			r.Header.Set("Mcp-Method", c.header)
		}

		if got := method(r); got != c.method {
			t.Errorf("%s: method %q, want %q", c.name, got, c.method)
		}

		if rest, err := io.ReadAll(r.Body); err != nil || string(rest) != c.body {
			t.Errorf("%s: the handler reads %d bytes of %d, %v", c.name, len(rest), len(c.body), err)
		}
	}

	r := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	r.Body = nil

	if got := method(r); got != "" {
		t.Errorf("no body: method %q", got)
	}
}

func TestAnUnauthorizedAnswerNamesTheChallenges(t *testing.T) {
	const bearer = `Bearer resource_metadata="https://mcp.example.com/.well-known/oauth-protected-resource"`

	for _, c := range []struct {
		name   string
		also   string
		status int
		want   []string
	}{
		{"without OIDC", "", http.StatusUnauthorized, []string{realm}},
		{"with OIDC", bearer, http.StatusUnauthorized, []string{bearer, realm}},
		{"a success", bearer, http.StatusOK, nil},
		{"a refusal", bearer, http.StatusForbidden, nil},
	} {
		rec := httptest.NewRecorder()
		(&challenging{ResponseWriter: rec, also: c.also}).WriteHeader(c.status)

		got := rec.Result().Header.Values("WWW-Authenticate")
		if rec.Code != c.status || strings.Join(got, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("%s: %d %q, want %d %q", c.name, rec.Code, got, c.status, c.want)
		}
	}
}

func TestBasicAuthNeedsTheUserAndTheAppToken(t *testing.T) {
	encode := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

	for _, c := range []struct {
		name    string
		payload string
	}{
		{"no base64", "alice:app token"},
		{"no colon", encode("alice")},
		{"no user", encode(":app token")},
		{"no token", encode("alice:")},
		{"nothing", ""},
	} {
		r := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"method":"tools/list"}`))

		info, err := Options{}.verifyBasic(t.Context(), c.payload, r)
		if info != nil || !errors.Is(err, auth.ErrInvalidToken) {
			t.Errorf("%s: %+v %v", c.name, info, err)
		}
	}

	// past the first contact OpenCloud is not asked, so no cloud is needed; the token keeps its colons
	r := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"method":"tools/list"}`))

	info, err := Options{}.verifyBasic(t.Context(), encode("alice:app token:with a colon"), r)
	if err != nil || info.UserID != "app-token:alice" {
		t.Fatalf("%+v %v", info, err)
	}

	if cred, ok := info.Extra[credentialsKey].(credentials); !ok || cred.user != "alice" || cred.app.Reveal() != "app token:with a colon" {
		t.Errorf("the credentials of alice are not kept")
	}
}

func TestTheExchangeTakesOnlyAnAccessToken(t *testing.T) {
	for _, c := range []struct {
		name    string
		status  int
		body    string
		invalid bool
	}{
		{"a refusal", http.StatusBadRequest, `{"error":"invalid_grant","error_description":"expired"}`, true},
		{"a refusal without a body", http.StatusUnauthorized, "", true},
		{"a failure", http.StatusInternalServerError, `{"error":"server_error"}`, false},
		{"a gateway", http.StatusBadGateway, "<html>bad gateway</html>", false},
		{"no access token", http.StatusOK, `{"token_type":"Bearer","expires_in":300}`, false},
		{"no JSON", http.StatusOK, "access_token=abc", false},
	} {
		o := provider(t, c.status, c.body)

		token, until, err := o.exchange(t.Context(), "subject", "https://cloud.example.com")
		if err == nil || token != "" || !until.IsZero() || errors.Is(err, auth.ErrInvalidToken) != c.invalid {
			t.Errorf("%s: %q %v %v", c.name, token, until, err)
		}
	}
}

func TestTheExchangedTokenEndsAMinuteEarly(t *testing.T) {
	for _, c := range []struct {
		name string
		body string
		// a token without expires_in is taken for a minute, so it counts as gone at once
		lasts time.Duration
	}{
		{"no expires_in", `{"access_token":"exchanged"}`, 0},
		{"an expires_in", `{"access_token":"exchanged","expires_in":600}`, 9 * time.Minute},
	} {
		o := provider(t, http.StatusOK, c.body)

		before := time.Now()
		token, until, err := o.exchange(t.Context(), "subject", "https://cloud.example.com")
		after := time.Now()

		if err != nil || token.Reveal() != "exchanged" {
			t.Errorf("%s: %q %v", c.name, token, err)

			continue
		}

		if until.Before(before.Add(c.lasts)) || until.After(after.Add(c.lasts)) {
			t.Errorf("%s: until %v, want %v from %v", c.name, until, c.lasts, before)
		}
	}
}

// provider is an OpenID Connect provider whose token endpoint answers status and body.
func provider(t *testing.T, status int, body string) *OIDC {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)

	return &OIDC{
		cfg:      OIDCConfig{ClientID: "opencloud-mcp", ClientSecret: "client secret", HTTPClient: srv.Client()},
		tokenURL: srv.URL,
	}
}
