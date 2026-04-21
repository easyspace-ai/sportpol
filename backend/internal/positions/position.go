package positions

import (
	"time"
)

// State matches product doc status for a single game position.
type State string

const (
	StateOpen         State = "open"
	StateStoppedOut   State = "stopped_out"
	StateManualClosed State = "manual_closed"
	StateGlobalFlat   State = "global_flat"
)

// Position is one outcome-token holding for risk monitoring.
type Position struct {
	ID               string    `json:"id"`
	MarketID         string    `json:"marketId"`
	EventID          string    `json:"eventId,omitempty"`
	TokenID          string    `json:"tokenId"`
	Shares           float64   `json:"shares"`
	AvgEntryPrice    float64   `json:"avgEntryPrice"`
	CostUSDC         float64   `json:"costUsdc"`
	StopTrailPct     float64   `json:"stopTrailPct"`
	State            State     `json:"state"`
	HighWaterMark    float64   `json:"highWaterMark"`
	MonitoringActive bool      `json:"monitoringActive"`
	GameStartAt      time.Time `json:"gameStartAt,omitempty"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
	// Paper marks a simulated position: risk sells use trading dry-run (no CLOB order).
	Paper bool `json:"paper,omitempty"`
	// OutcomeLabel is a short UI label for the held side (e.g. team name), optional.
	OutcomeLabel string `json:"outcomeLabel,omitempty"`
}

// RiskConfig is global monitor configuration (hot-reload via PATCH).
type RiskConfig struct {
	DefaultStopTrailPct float64 `json:"defaultStopTrailPct"`
	GlobalTakeProfitPct float64 `json:"globalTakeProfitPct"`
	MinTickDebounceMs   int     `json:"minTickDebounceMs"`
}

func DefaultRiskConfig() RiskConfig {
	return RiskConfig{
		DefaultStopTrailPct: 0.10,
		GlobalTakeProfitPct: 0.30,
		MinTickDebounceMs:   100,
	}
}
