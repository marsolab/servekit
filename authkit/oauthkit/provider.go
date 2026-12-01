// Package oauthkit selects an authentication provider for HTTP APIs.
package oauthkit

import (
	"context"
	"flag"
	"fmt"

	"github.com/marsolab/servekit/authkit/oauthkit/clerk"
	"github.com/marsolab/servekit/authkit/oauthkit/kinde"
	"github.com/marsolab/servekit/httpkit"
)

// Provider authenticates requests and identifies the authenticated user.
type Provider interface {
	AuthMiddleware() httpkit.Middleware
	Subject(ctx context.Context) string
}

// KindeConfig contains Kinde tenant credentials and client options.
type KindeConfig struct {
	Domain       string
	ClientID     string
	ClientSecret string
	Options      []kinde.Option
}

// Config selects the provider to initialize. The default provider is Clerk.
type Config struct {
	Provider string
	Kinde    KindeConfig
	Clerk    clerk.Config
}

// RegisterFlags binds the provider selector to the application's flag set.
func (c *Config) RegisterFlags(fs *flag.FlagSet) {
	if c.Provider == "" {
		c.Provider = "clerk"
	}

	fs.StringVar(&c.Provider, "oauth-provider", c.Provider, "OAuth provider (kinde or clerk)")
}

// NewProvider initializes only the selected provider.
func NewProvider(cfg Config) (Provider, error) {
	switch cfg.Provider {
	case "kinde":
		client, err := kinde.NewClient(cfg.Kinde.Domain, cfg.Kinde.ClientID, cfg.Kinde.ClientSecret, cfg.Kinde.Options...)
		if err != nil {
			return nil, fmt.Errorf("initialize kinde: %w", err)
		}

		return client, nil
	case "clerk", "":
		client, err := clerk.NewClient(cfg.Clerk)
		if err != nil {
			return nil, fmt.Errorf("initialize clerk: %w", err)
		}

		return client, nil
	default:
		return nil, fmt.Errorf("unknown OAuth provider %q (want kinde or clerk)", cfg.Provider)
	}
}
