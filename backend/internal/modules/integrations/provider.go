package integrations

import (
	"context"
	"log/slog"
	"sort"
)

// Provider is one external data source. Implementations live in their own modules.
type Provider interface {
	Name() string
	// Sync pulls the latest data for one integration. It runs in the worker, may be retried, and
	// therefore must be idempotent (upsert by external ID, never blind insert).
	Sync(ctx context.Context, sc *SyncContext) (Stats, error)
}

// Disconnecter is implemented by providers that must clean up remotely (e.g. revoke a token).
type Disconnecter interface {
	OnDisconnect(ctx context.Context, integ *Integration, creds *Credentials) error
}

// SyncContext is everything a provider needs for one sync run.
type SyncContext struct {
	Integration *Integration
	// Credentials is nil for providers that need none.
	Credentials *Credentials
	// SaveCredentials persists refreshed tokens mid-sync.
	SaveCredentials func(ctx context.Context, c *Credentials) error
	Log             *slog.Logger
}

type Registry struct {
	providers map[string]Provider
}

func NewRegistry(providers ...Provider) *Registry {
	r := &Registry{providers: map[string]Provider{}}
	for _, p := range providers {
		r.providers[p.Name()] = p
	}
	return r
}

func (r *Registry) Get(name string) (Provider, bool) {
	p, ok := r.providers[name]
	return p, ok
}

func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.providers))
	for n := range r.providers {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
