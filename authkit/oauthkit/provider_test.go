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
	"github.com/maxatome/go-testdeep/td"
)

func TestProviderSelection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			issuer := "http://" + r.Host
			td.CmpNoError(t, json.NewEncoder(w).Encode(kinde.OIDCConfig{Issuer: issuer, JWKSURI: issuer + "/jwks"}))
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
			td.Require(t).CmpNoError(fs.Parse(args))
			p, err := oauthkit.NewProvider(cfg)
			if name == "unknown" {
				td.Require(t).CmpError(err)
				td.Require(t).Nil(p)
				return
			}
			td.Require(t).CmpNoError(err)
			if name == "" || name == "clerk" {
				td.Cmp(t, p, td.Isa((*clerk.Client)(nil)))
			} else {
				td.Cmp(t, p, td.Isa((*kinde.Client)(nil)))
			}
		})
	}
}

func TestDefaultProviderWithoutFlags(t *testing.T) {
	p, err := oauthkit.NewProvider(oauthkit.Config{Clerk: clerk.Config{SecretKey: "test-secret"}})
	td.Require(t).CmpNoError(err)
	td.Cmp(t, p, td.Isa((*clerk.Client)(nil)))
}

func TestProviderInitializationError(t *testing.T) {
	for _, cfg := range []oauthkit.Config{{Provider: "kinde"}, {Provider: "clerk"}} {
		p, err := oauthkit.NewProvider(cfg)
		td.CmpNil(t, p)
		td.CmpError(t, err)
	}
}
