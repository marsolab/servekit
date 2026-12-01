// Package clerk integrates Clerk session authentication and the Backend API.
package clerk

import (
	"context"
	"errors"
	"net/http"
	"strings"

	sdk "github.com/clerk/clerk-sdk-go/v2"
	clerkhttp "github.com/clerk/clerk-sdk-go/v2/http"
	"github.com/clerk/clerk-sdk-go/v2/jwks"
	"github.com/clerk/clerk-sdk-go/v2/user"

	"github.com/marsolab/servekit/errkit"
	"github.com/marsolab/servekit/httpkit"
)

// Config configures a single Clerk instance.
type Config struct {
	SecretKey         string
	AuthorizedParties []string
	HTTPClient        *http.Client
}

// Client authenticates session tokens and provides access to Clerk users.
type Client struct {
	Users  *user.Client
	verify httpkit.Middleware
}

// NewClient builds instance-scoped clients using the supplied secret key.
func NewClient(cfg Config) (*Client, error) {
	if strings.TrimSpace(cfg.SecretKey) == "" {
		return nil, errors.New("clerk: secret key is required")
	}

	api := &sdk.ClientConfig{}
	api.Key = sdk.String(cfg.SecretKey)
	api.HTTPClient = cfg.HTTPClient

	verify := clerkhttp.WithHeaderAuthorization(
		clerkhttp.JWKSClient(jwks.NewClient(api)),
		clerkhttp.AuthorizedPartyMatches(cfg.AuthorizedParties...),
		clerkhttp.AuthorizationJWTExtractor(func(r *http.Request) string {
			scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
			if strings.EqualFold(scheme, "Bearer") {
				return token
			}

			return ""
		}),
		clerkhttp.AuthorizationFailureHandler(http.HandlerFunc(unauthenticated)),
	)

	return &Client{Users: user.NewClient(api), verify: verify}, nil
}

func unauthenticated(w http.ResponseWriter, r *http.Request) {
	httpkit.ErrorHTTP(w, r, errkit.ErrUnauthenticated)
}

// AuthMiddleware requires a verified Clerk session before invoking the handler.
func (c *Client) AuthMiddleware() httpkit.Middleware {
	return func(next http.Handler) http.Handler {
		verified := c.verify(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, _ := sdk.SessionClaimsFromContext(r.Context())
			if claims == nil || claims.Subject == "" || claims.SessionID == "" || claims.Expiry == nil {
				unauthenticated(w, r)

				return
			}

			next.ServeHTTP(w, r)
		}))

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// The SDK forwards unauthenticated requests with their original context.
			ctx := sdk.ContextWithSessionClaims(r.Context(), nil)
			verified.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// Subject returns the authenticated Clerk user ID, or an empty string.
func (*Client) Subject(ctx context.Context) string {
	claims, _ := sdk.SessionClaimsFromContext(ctx)
	if claims == nil {
		return ""
	}

	return claims.Subject
}
