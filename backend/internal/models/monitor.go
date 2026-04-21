package models

// PortfolioSnapshot is pushed over GET /ws/monitor and GET /monitor/snapshot.
type PortfolioSnapshot struct {
	TotalCostUSDC       float64                `json:"totalCostUsdc"`
	TotalMarkValueBid   float64                `json:"totalMarkValueBid"`
	UnrealizedMidUSDC   float64                `json:"unrealizedMidUsdc"`
	UnrealizedPctMid    float64                `json:"unrealizedPctMid"`
	GlobalTPThresholdUSDC float64              `json:"globalTpThresholdUsdc"`
	GlobalTPProgressPct float64                `json:"globalTpProgressPct"`
	Positions           []PositionSnapshotRow  `json:"positions"`
	Risk                RiskConfigSnapshot     `json:"risk"`
	Timestamp           string                 `json:"timestamp"`
}

type PositionSnapshotRow struct {
	ID               string  `json:"id"`
	MarketID         string  `json:"marketId"`
	EventID          string  `json:"eventId,omitempty"`
	TokenID          string  `json:"tokenId"`
	Shares           float64 `json:"shares"`
	CostUSDC         float64 `json:"costUsdc"`
	StopTrailPct     float64 `json:"stopTrailPct"`
	OutcomeLabel     string  `json:"outcomeLabel,omitempty"`
	State            string  `json:"state"`
	MonitoringActive bool    `json:"monitoringActive"`
	HighWaterMark    float64 `json:"highWaterMark"`
	Bid              float64 `json:"bid,omitempty"`
	Ask              float64 `json:"ask,omitempty"`
	Mid              float64 `json:"mid,omitempty"`
	UnrealizedMid    float64 `json:"unrealizedMidUsdc"`
	Paper            bool    `json:"paper,omitempty"`
}

type RiskConfigSnapshot struct {
	DefaultStopTrailPct float64 `json:"defaultStopTrailPct"`
	GlobalTakeProfitPct float64 `json:"globalTakeProfitPct"`
}

type RegisterPositionRequest struct {
	ID               string  `json:"id,omitempty"`
	MarketID         string  `json:"marketId"`
	EventID          string  `json:"eventId,omitempty"`
	TokenID          string  `json:"tokenId"`
	Shares           float64 `json:"shares"`
	AvgEntryPrice    float64 `json:"avgEntryPrice"`
	CostUSDC         float64 `json:"costUsdc"`
	StopTrailPct     float64 `json:"stopTrailPct,omitempty"`
	OutcomeLabel     string  `json:"outcomeLabel,omitempty"`
	Paper            *bool   `json:"paper,omitempty"`
}

type PatchRiskConfigRequest struct {
	DefaultStopTrailPct *float64 `json:"defaultStopTrailPct,omitempty"`
	GlobalTakeProfitPct *float64 `json:"globalTakeProfitPct,omitempty"`
	MinTickDebounceMs   *int     `json:"minTickDebounceMs,omitempty"`
}
