package monitor

import (
	"context"
	"errors"
	"sync"

	"liujie/backend/internal/domain/ports"
	"liujie/backend/internal/feed"
	"liujie/backend/internal/models"
	"liujie/backend/internal/positions"
	"liujie/backend/internal/realtime"
	"liujie/backend/internal/risk"
	"liujie/backend/internal/trading"
)

// Coordinator wires CLOB price feed to the risk engine (start/stop lifecycle).
type Coordinator struct {
	poly  ports.PolymarketGateway
	pos   *positions.Store
	trade *trading.Service
	hub   *realtime.Hub

	eng  *risk.Engine
	feed *feed.CLOBPriceFeed

	mu      sync.Mutex
	running bool
	cancel  context.CancelFunc
}

func NewCoordinator(poly ports.PolymarketGateway, pos *positions.Store, trade *trading.Service, hub *realtime.Hub) *Coordinator {
	eng := risk.NewEngine(pos, trade, hub)
	fd := feed.NewCLOBPriceFeed(poly, func(t feed.Tick) {
		eng.OnTick(context.Background(), t)
	})
	return &Coordinator{
		poly:  poly,
		pos:   pos,
		trade: trade,
		hub:   hub,
		eng:   eng,
		feed:  fd,
	}
}

// Snapshot returns the latest portfolio view (works while feed is stopped).
func (c *Coordinator) Snapshot() models.PortfolioSnapshot {
	return c.eng.BuildSnapshot()
}

// Start opens the Polymarket BBO stream for all open position token IDs.
func (c *Coordinator) Start() error {
	c.mu.Lock()
	if c.running {
		c.mu.Unlock()
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.running = true
	c.cancel = cancel
	c.mu.Unlock()

	open := c.pos.ListOpen()
	ids := make([]string, 0, len(open))
	for _, p := range open {
		if p.TokenID != "" {
			ids = append(ids, p.TokenID)
		}
	}
	if len(ids) == 0 {
		cancel()
		c.mu.Lock()
		c.running = false
		c.cancel = nil
		c.mu.Unlock()
		return errors.New("no open positions with tokenId to subscribe")
	}
	debounce := c.pos.RiskConfig().MinTickDebounceMs
	if err := c.feed.Start(ctx, ids, debounce); err != nil {
		cancel()
		c.mu.Lock()
		c.running = false
		c.cancel = nil
		c.mu.Unlock()
		return err
	}
	return nil
}

// Stop tears down the websocket subscription.
func (c *Coordinator) Stop() {
	c.mu.Lock()
	if !c.running {
		c.mu.Unlock()
		return
	}
	c.running = false
	cancel := c.cancel
	c.cancel = nil
	c.mu.Unlock()
	c.feed.Stop()
	if cancel != nil {
		cancel()
	}
}

// Running reports whether the market feed is active.
func (c *Coordinator) Running() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.running && c.feed.Running()
}
