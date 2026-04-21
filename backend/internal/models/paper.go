package models

// PaperResolveRequest parses a Polymarket event URL and loads Gamma metadata.
type PaperResolveRequest struct {
	URL string `json:"url"`
}

// PaperResolveResponse is the outcome picker payload for the paper test tab.
type PaperResolveResponse struct {
	Slug    string               `json:"slug"`
	EventID string               `json:"eventId"`
	Title   string               `json:"title"`
	Markets []PaperResolvedMarket `json:"markets"`
}

// PaperResolvedMarket is one conditional market under an event.
type PaperResolvedMarket struct {
	MarketID string            `json:"marketId"`
	Question string            `json:"question"`
	Outcomes []PaperOutcomeRef `json:"outcomes"`
}

// PaperOutcomeRef is one tradeable outcome token.
type PaperOutcomeRef struct {
	TokenID string `json:"tokenId"`
	Outcome string `json:"outcome"`
}

// PaperSimulateBuyRequest registers an open paper position from USDC notional.
type PaperSimulateBuyRequest struct {
	MarketID     string  `json:"marketId"`
	EventID      string  `json:"eventId,omitempty"`
	TokenID      string  `json:"tokenId"`
	Usdc         float64 `json:"usdc"`
	StopTrailPct float64 `json:"stopTrailPct,omitempty"`
	Arm          bool    `json:"arm,omitempty"`
}
