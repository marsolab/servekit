package clerk_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdk "github.com/clerk/clerk-sdk-go/v2"
	"github.com/cristalhq/jwt/v5"
	"github.com/marsolab/servekit/authkit/jwtkit"
	"github.com/marsolab/servekit/authkit/oauthkit/clerk"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestClerkClient(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	n := base64.RawURLEncoding.EncodeToString(key.N.Bytes())
	keys, err := json.Marshal(jwtkit.KeyStore{Keys: []jwtkit.Key{{
		Kid: "test", Kty: "RSA", Alg: "RS256", Use: "sig", N: n,
		E: base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
	}}})
	if err != nil {
		t.Fatal(err)
	}

	secret := "sk_test_" + n[:16]
	client, err := clerk.NewClient(clerk.Config{
		SecretKey: secret, AuthorizedParties: []string{"https://app.example"},
		HTTPClient: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("Authorization") != "Bearer "+secret {
				t.Error("missing instance secret")
			}
			var body string
			switch r.URL.Path {
			case "/v1/jwks":
				body = string(keys)
			case "/v1/users/user_test":
				body = `{"id":"user_test"}`
			default:
				return nil, fmt.Errorf("unexpected SDK request %s", r.URL.Path)
			}
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
		})},
	})
	if err != nil {
		t.Fatal(err)
	}
	u, err := client.Users.Get(t.Context(), "user_test")
	if err != nil || u.ID != "user_test" {
		t.Fatalf("fetch Clerk user: %v, %v", u, err)
	}

	signer, err := jwt.NewSignerRS(jwt.RS256, key)
	if err != nil {
		t.Fatal(err)
	}
	builder := jwt.NewBuilder(signer, jwt.WithKeyID("test"))
	token := func(sid, party string, expiry time.Time) string {
		t.Helper()
		tok, err := builder.Build(
			map[string]any{"iss": "https://clerk.example", "sub": "user_test", "sid": sid, "azp": party, "exp": expiry.Unix()},
		)
		if err != nil {
			t.Fatal(err)
		}
		return tok.String()
	}

	handler := client.AuthMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := client.Subject(r.Context()); got != "user_test" {
			t.Errorf("unexpected subject %q", got)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	future := time.Now().Add(time.Hour)
	valid := token("sess_test", "https://app.example", future)
	parts := strings.Split(valid, ".")
	other := strings.Split(token("sess_other", "https://app.example", future), ".")
	parts[2] = other[2]
	for name, tc := range map[string]struct {
		header string
		status int
	}{
		"session":           {"Bearer " + valid, http.StatusNoContent},
		"missing":           {"", http.StatusUnauthorized},
		"bare token":        {valid, http.StatusUnauthorized},
		"malformed":         {"Bearer invalid", http.StatusUnauthorized},
		"invalid signature": {"Bearer " + strings.Join(parts, "."), http.StatusUnauthorized},
		"expired":           {"Bearer " + token("sess_test", "https://app.example", time.Now().Add(-time.Hour)), http.StatusUnauthorized},
		"wrong party":       {"Bearer " + token("sess_test", "https://other.example", future), http.StatusUnauthorized},
		"missing session":   {"Bearer " + token("", "https://app.example", future), http.StatusUnauthorized},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := sdk.ContextWithSessionClaims(
				t.Context(),
				&sdk.SessionClaims{
					RegisteredClaims: sdk.RegisteredClaims{Subject: "prior", Expiry: sdk.Int64(future.Unix())},
					Claims:           sdk.Claims{SessionID: "prior_session"},
				},
			)
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
			req.Header.Set("Authorization", tc.header)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != tc.status {
				t.Fatalf("status %d, want %d", w.Code, tc.status)
			}
		})
	}
}
