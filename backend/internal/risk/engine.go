package risk

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"liujie/backend/internal/feed"
	"liujie/backend/internal/models"
	"liujie/backend/internal/positions"
)

// SnapshotSink receives portfolio JSON after each evaluation.
type SnapshotSink interface {
	BroadcastSnapshot(v any)
}

// Engine evaluates trailing stops and global take-profit on each price tick.
type Engine struct {
	pos   *positions.Store
	trade Trader
	sink  SnapshotSink

	mu     sync.Mutex
	prices map[string]feed.Tick
}

func NewEngine(pos *positions.Store, trade Trader, sink SnapshotSink) *Engine {
	if sink == nil {
		sink = noopSink{}
	}
	return &Engine{
		pos:    pos,
		trade:  trade,
		sink:   sink,
		prices: make(map[string]feed.Tick),
	}
}

// OnTick updates cached BBO and runs risk checks.
func (e *Engine) OnTick(ctx context.Context, t feed.Tick) {
	e.mu.Lock()
	e.prices[t.TokenID] = t
	e.mu.Unlock()
	e.evaluate(ctx)
}

func (e *Engine) evaluate(ctx context.Context) {
	e.applyTrailingStops(ctx)
	e.applyGlobalTakeProfit(ctx)
	e.broadcastSnapshot()
}

func (e *Engine) price(tokenID string) (feed.Tick, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	p, ok := e.prices[tokenID]
	return p, ok
}

func (e *Engine) applyTrailingStops(ctx context.Context) {
	open := e.pos.ListOpen()
	for _, p := range open {
		if p.State != positions.StateOpen || !p.MonitoringActive {
			continue
		}
		tick, ok := e.price(p.TokenID)
		if !ok || tick.Mid <= 0 {
			continue
		}
		_, _ = e.pos.Update(p.ID, func(x *positions.Position) {
			if x.HighWaterMark <= 0 {
				x.HighWaterMark = tick.Mid
			} else if tick.Mid > x.HighWaterMark {
				x.HighWaterMark = tick.Mid
			}
		})
		ref, _ := e.pos.Get(p.ID)
		if ref == nil {
			continue
		}
		if tick.Bid <= 0 {
			continue
		}
		if !TrailingStopTriggered(ref.HighWaterMark, tick.Bid, ref.StopTrailPct) {
			continue
		}
		key := "risk-trail-" + ref.ID
		if !e.pos.TryClaimRiskKey(key) {
			continue
		}
		_, err := e.trade.MarketSellShares(ctx, ref.TokenID, ref.Shares, ref.Paper)
		if err != nil {
			e.pos.ReleaseRiskKey(key)
			continue
		}
		_, _ = e.pos.Update(ref.ID, func(x *positions.Position) {
			x.State = positions.StateStoppedOut
		})
	}
}

// applyGlobalTakeProfit only considers non-paper (live) positions. Paper positions are for
// simulation and must exit via trailing stop (dry-run), not portfolio-wide global TP.
func (e *Engine) applyGlobalTakeProfit(ctx context.Context) {
	open := e.pos.ListOpen()
	live := make([]positions.Position, 0, len(open))
	for _, p := range open {
		if !p.Paper {
			live = append(live, p)
		}
	}
	if len(live) == 0 {
		return
	}
	cfg := e.pos.RiskConfig()
	var totalCost, totalBid float64
	allPriced := true
	for _, p := range live {
		totalCost += p.CostUSDC
		tick, ok := e.price(p.TokenID)
		if !ok || tick.Bid <= 0 {
			allPriced = false
			break
		}
		totalBid += p.Shares * tick.Bid
	}
	if !allPriced || totalCost <= 0 {
		return
	}
	if !GlobalTakeProfitTriggered(totalCost, totalBid, cfg.GlobalTakeProfitPct) {
		return
	}
	day := time.Now().UTC().Format("2006-01-02")
	key := "risk-global-tp-" + day
	if !e.pos.TryClaimRiskKey(key) {
		return
	}
	if err := e.trade.CancelAllOrders(ctx); err != nil {
		e.pos.ReleaseRiskKey(key)
		return
	}
	for _, p := range live {
		_, _ = e.trade.MarketSellShares(ctx, p.TokenID, p.Shares, p.Paper)
		_, _ = e.pos.Update(p.ID, func(x *positions.Position) {
			x.State = positions.StateGlobalFlat
		})
	}
}

func (e *Engine) broadcastSnapshot() {
	snap := e.BuildSnapshot()
	e.sink.BroadcastSnapshot(snap)
}

// BuildSnapshot computes dashboard fields (uses mid for unrealized display).
func (e *Engine) BuildSnapshot() models.PortfolioSnapshot {
	cfg := e.pos.RiskConfig()
	all := e.pos.List()

	var totalCost, totalBid, totalMid float64
	rows := make([]models.PositionSnapshotRow, 0, len(all))

	e.mu.Lock()
	prices := make(map[string]feed.Tick, len(e.prices))
	for k, v := range e.prices {
		prices[k] = v
	}
	e.mu.Unlock()

	for _, p := range all {
		tk, ok := prices[p.TokenID]
		bid, ask, mid := tk.Bid, tk.Ask, tk.Mid
		unrealized := 0.0
		if p.Shares > 0 && mid > 0 {
			unrealized = p.Shares*mid - p.CostUSDC
		}
		rows = append(rows, models.PositionSnapshotRow{
			ID:               p.ID,
			MarketID:         p.MarketID,
			EventID:          p.EventID,
			TokenID:          p.TokenID,
			Shares:           p.Shares,
			CostUSDC:         p.CostUSDC,
			StopTrailPct:     p.StopTrailPct,
			OutcomeLabel:     p.OutcomeLabel,
			State:            string(p.State),
			MonitoringActive: p.MonitoringActive,
			HighWaterMark:    p.HighWaterMark,
			Bid:              bid,
			Ask:              ask,
			Mid:              mid,
			UnrealizedMid:    unrealized,
			Paper:            p.Paper,
		})
		if p.State != positions.StateOpen {
			continue
		}
		// Portfolio totals + global TP progress match applyGlobalTakeProfit (live only).
		if p.Paper {
			continue
		}
		totalCost += p.CostUSDC
		if ok && bid > 0 {
			totalBid += p.Shares * bid
		}
		if ok && mid > 0 {
			totalMid += p.Shares * mid
		}
	}

	unrealizedMid := totalMid - totalCost
	unrealizedPct := 0.0
	if totalCost > 0 {
		unrealizedPct = unrealizedMid / totalCost
	}
	threshold := totalCost * cfg.GlobalTakeProfitPct
	progress := 0.0
	if threshold > 0 {
		progress = (totalBid - totalCost) / threshold
		if progress < 0 {
			progress = 0
		}
		if progress > 1 {
			progress = 1
		}
	}

	return models.PortfolioSnapshot{
		TotalCostUSDC:         totalCost,
		TotalMarkValueBid:     totalBid,
		UnrealizedMidUSDC:     unrealizedMid,
		UnrealizedPctMid:      unrealizedPct,
		GlobalTPThresholdUSDC: threshold,
		GlobalTPProgressPct:   progress * 100,
		Positions:             rows,
		Risk: models.RiskConfigSnapshot{
			DefaultStopTrailPct: cfg.DefaultStopTrailPct,
			GlobalTakeProfitPct: cfg.GlobalTakeProfitPct,
		},
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
}

func (e *Engine) SnapshotJSON() ([]byte, error) {
	return json.Marshal(e.BuildSnapshot())
}

type noopSink struct{}

func (noopSink) BroadcastSnapshot(any) {}
