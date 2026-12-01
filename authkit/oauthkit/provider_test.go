package oauthkit_test

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/marsolab/servekit/authkit/oauthkit"
	"github.com/marsolab/servekit/authkit/oauthkit/clerk"
	"github.com/marsolab/servekit/authkit/oauthkit/kinde"
)

func TestProviderSelection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			issuer := "http://" + r.Host
			if err := json.NewEncoder(w).Encode(kinde.OIDCConfig{Issuer: issuer, JWKSURI: issuer + "/jwks"}); err != nil {
				t.Error(err)
			}
		case "/jwks":
			fmt.Fprint(w, `{"keys":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	for _, name := range []string{"", "kinde", "clerk", "unknown"} {
		t.Run("provider="+name, func(t *testing.T) {
			var cfg oauthkit.Config
			if name == "kinde" {
				cfg.Kinde.Domain = server.URL
			}
			if name == "" || name == "clerk" {
				cfg.Clerk.SecretKey = "test-secret"
			}
			fs := flag.NewFlagSet("test", flag.ContinueOnError)
			cfg.RegisterFlags(fs)
			var args []string
			if name != "" {
				args = []string{"-oauth-provider=" + name}
			}
			if err := fs.Parse(args); err != nil {
				t.Fatal(err)
			}
			p, err := oauthkit.NewProvider(cfg)
			if name == "unknown" {
				if err == nil || p != nil {
					t.Fatalf("expected unknown provider error, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if name == "" || name == "clerk" {
				if _, ok := p.(*clerk.Client); !ok {
					t.Fatalf("got %T, want Clerk", p)
				}
			} else if _, ok := p.(*kinde.Client); !ok {
				t.Fatalf("got %T, want Kinde", p)
			}
		})
	}
}

func TestDefaultProviderWithoutFlags(t *testing.T) {
	p, err := oauthkit.NewProvider(oauthkit.Config{Clerk: clerk.Config{SecretKey: "test-secret"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.(*clerk.Client); !ok {
		t.Fatalf("got %T, want Clerk", p)
	}
}

func TestProviderInitializationError(t *testing.T) {
	for _, cfg := range []oauthkit.Config{{Provider: "kinde"}, {Provider: "clerk"}} {
		p, err := oauthkit.NewProvider(cfg)
		if p != nil || err == nil {
			t.Errorf("expected initialization error for %q", cfg.Provider)
		}
	}
}
