package risk

import (
	"context"
	"testing"

	"github.com/GoPolymarket/polymarket-go-sdk/pkg/clob/clobtypes"
	"liujie/backend/internal/feed"
	"liujie/backend/internal/positions"
)

type mockTrader struct {
	sellDryRuns []bool
}

func (m *mockTrader) MarketSellShares(ctx context.Context, tokenID string, shares float64, dryRun bool) (*clobtypes.OrderResponse, error) {
	m.sellDryRuns = append(m.sellDryRuns, dryRun)
	return &clobtypes.OrderResponse{ID: "mock", Status: "filled"}, nil
}

func (m *mockTrader) CancelAllOrders(ctx context.Context) error { return nil }

func TestEngine_TrailingStopPaperUsesDryRunSell(t *testing.T) {
	store := positions.NewStore()
	store.ReplaceRiskConfig(positions.RiskConfig{
		DefaultStopTrailPct: 0.1,
		GlobalTakeProfitPct: 0,
		MinTickDebounceMs:   100,
	})
	mt := &mockTrader{}
	eng := NewEngine(store, mt, noopSink{})
	store.Upsert(positions.Position{
		ID: "p1", MarketID: "m", TokenID: "tok",
		Shares: 10, CostUSDC: 5, AvgEntryPrice: 0.5,
		StopTrailPct: 0.1, State: positions.StateOpen,
		MonitoringActive: true, Paper: true,
	})
	ctx := context.Background()
	eng.OnTick(ctx, feed.Tick{TokenID: "tok", Mid: 0.8, Bid: 0.79, Ask: 0.81})
	eng.OnTick(ctx, feed.Tick{TokenID: "tok", Mid: 0.75, Bid: 0.71, Ask: 0.72})
	if len(mt.sellDryRuns) != 1 || !mt.sellDryRuns[0] {
		t.Fatalf("expected one dry-run sell for paper, got %+v", mt.sellDryRuns)
	}
	ref, ok := store.Get("p1")
	if !ok || ref.State != positions.StateStoppedOut {
		t.Fatalf("expected stopped_out, got ok=%v state=%v", ok, ref)
	}
}

func TestEngine_GlobalTakeProfitIgnoresPaperPositions(t *testing.T) {
	store := positions.NewStore()
	store.ReplaceRiskConfig(positions.RiskConfig{
		DefaultStopTrailPct:   0.1,
		GlobalTakeProfitPct: 0.3,
		MinTickDebounceMs:   100,
	})
	mt := &mockTrader{}
	eng := NewEngine(store, mt, noopSink{})
	store.Upsert(positions.Position{
		ID: "paper1", MarketID: "m", TokenID: "tokp",
		Shares: 10, CostUSDC: 10, AvgEntryPrice: 1,
		StopTrailPct: 0.1, State: positions.StateOpen,
		MonitoringActive: true, Paper: true,
	})
	ctx := context.Background()
	// Strong profit vs cost would trigger global TP if paper were included; it must not.
	eng.OnTick(ctx, feed.Tick{TokenID: "tokp", Mid: 0.99, Bid: 1.5, Ask: 1.51})
	ref, ok := store.Get("paper1")
	if !ok || ref.State != positions.StateOpen {
		t.Fatalf("paper position must stay open, got ok=%v state=%v", ok, ref.State)
	}
	if len(mt.sellDryRuns) != 0 {
		t.Fatalf("expected no sells from global TP on paper-only, got %v", mt.sellDryRuns)
	}
}

func TestEngine_TrailingStopLivePassesDryRunFalse(t *testing.T) {
	store := positions.NewStore()
	store.ReplaceRiskConfig(positions.RiskConfig{
		DefaultStopTrailPct: 0.1,
		GlobalTakeProfitPct: 0,
		MinTickDebounceMs:   100,
	})
	mt := &mockTrader{}
	eng := NewEngine(store, mt, noopSink{})
	store.Upsert(positions.Position{
		ID: "p2", MarketID: "m", TokenID: "tok2",
		Shares: 10, CostUSDC: 5, AvgEntryPrice: 0.5,
		StopTrailPct: 0.1, State: positions.StateOpen,
		MonitoringActive: true, Paper: false,
	})
	ctx := context.Background()
	eng.OnTick(ctx, feed.Tick{TokenID: "tok2", Mid: 0.8, Bid: 0.79, Ask: 0.81})
	eng.OnTick(ctx, feed.Tick{TokenID: "tok2", Mid: 0.75, Bid: 0.71, Ask: 0.72})
	if len(mt.sellDryRuns) != 1 || mt.sellDryRuns[0] {
		t.Fatalf("expected one sell with dryRun=false for live, got %+v", mt.sellDryRuns)
	}
}
