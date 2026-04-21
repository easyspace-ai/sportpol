package models

type NBAMarketSelection struct {
	TokenID string  `json:"tokenId"`
	Outcome string  `json:"outcome"`
	Price   float64 `json:"price,omitempty"`
}

type ResolvedNBAMarket struct {
	EventID     string               `json:"eventId"`
	EventSlug   string               `json:"eventSlug"`
	EventTitle  string               `json:"eventTitle"`
	MarketID    string               `json:"marketId"`
	MarketSlug  string               `json:"marketSlug"`
	Question    string               `json:"question"`
	HomeTeam    string               `json:"homeTeam"`
	AwayTeam    string               `json:"awayTeam"`
	HomeTokenID string               `json:"homeTokenId"`
	AwayTokenID string               `json:"awayTokenId"`
	Selections  []NBAMarketSelection `json:"selections"`
	Liquidity   string               `json:"liquidity,omitempty"`
	Volume24h   string               `json:"volume24h,omitempty"`
}

type Quote struct {
	TokenID   string  `json:"tokenId"`
	Midpoint  float64 `json:"midpoint,omitempty"`
	BestBid   float64 `json:"bestBid,omitempty"`
	BestAsk   float64 `json:"bestAsk,omitempty"`
	BuyPrice  float64 `json:"buyPrice,omitempty"`
	SellPrice float64 `json:"sellPrice,omitempty"`
}

type MarketQuote struct {
	MarketID  string `json:"marketId"`
	HomeToken Quote  `json:"homeToken"`
	AwayToken Quote  `json:"awayToken"`
}

type PlaceOrderRequest struct {
	TokenID    string  `json:"tokenId"`
	Side       string  `json:"side"` // BUY/SELL
	AmountUSDC float64 `json:"amountUsdc"`
	Price      float64 `json:"price,omitempty"`
	OrderType  string  `json:"orderType,omitempty"` // GTC/FAK/FOK/GTD
	DryRun     bool    `json:"dryRun,omitempty"`
}

type PriceTier string

const (
	TierA PriceTier = "A"
	TierB PriceTier = "B"
	TierC PriceTier = "C"
)

type HomeMarketItem struct {
	ID              string     `json:"id"`
	EventID         string     `json:"eventId,omitempty"`
	Question        string     `json:"question"`
	League          string     `json:"league"`
	StartTime       string     `json:"startTime"`
	YesTokenID      string     `json:"yesTokenId,omitempty"`
	NoTokenID       string     `json:"noTokenId,omitempty"`
	OpenPrice       float64    `json:"openPrice"`
	BestBid         float64    `json:"bestBid"`
	BestAsk         float64    `json:"bestAsk"`
	MidPrice        float64    `json:"midPrice"`
	Spread          float64    `json:"spread"`
	BidDepth        float64    `json:"bidDepth"`
	AskDepth        float64    `json:"askDepth"`
	Volume24h       float64    `json:"volume24h"`
	PolymarketURL   string     `json:"polymarketUrl,omitempty"`
	// ChineseSubtitle e.g. "尼克斯 vs 老鹰" from teams.json mapping.
	ChineseSubtitle string     `json:"chineseSubtitle,omitempty"`
	Tier            *PriceTier `json:"tier"`
	SuggestedAmount float64    `json:"suggestedAmount"`
	MarketID        string     `json:"marketId,omitempty"`
	ConditionID     string     `json:"conditionId,omitempty"`
	Status          string     `json:"status,omitempty"` // PRE/LIVE/FINAL
}

type HomeMarketsData struct {
	Markets []HomeMarketItem `json:"markets"`
}

type APIResponse[T any] struct {
	Success   bool   `json:"success"`
	Data      T      `json:"data"`
	Timestamp string `json:"timestamp"`
	Cached    bool   `json:"cached"`
}

// MarketSellRequest is used by POST /trading/market-sell (outcome token, share amount).
type MarketSellRequest struct {
	TokenID string  `json:"tokenId"`
	Shares  float64 `json:"shares"`
	DryRun  bool    `json:"dryRun,omitempty"`
}

// CloseAllTradingRequest optional explicit sells (e.g. from UI positions); when empty, server uses positions store.
type CloseAllTradingRequest struct {
	Sells []CloseAllSellLeg `json:"sells,omitempty"`
}

// CloseAllSellLeg is one outcome to liquidate.
type CloseAllSellLeg struct {
	TokenID string  `json:"tokenId"`
	Shares  float64 `json:"shares"`
}
