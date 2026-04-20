package nba

import "context"

// Provider is intentionally minimal for phase-1.
// Polymarket remains the primary data source.
type Provider interface {
	ValidateMatchup(ctx context.Context, home, away string) (bool, error)
}

type NoopProvider struct{}

func (NoopProvider) ValidateMatchup(_ context.Context, _, _ string) (bool, error) {
	return true, nil
}
