package feed

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/GoPolymarket/polymarket-go-sdk/pkg/clob/ws"
)

// Tick is a consolidated BBO update for one outcome token.
type Tick struct {
	TokenID string
	Bid     float64
	Ask     float64
	Mid     float64
	At      time.Time
}

// WSProvider supplies a CLOB ws.Client (public BBO does not require trading auth).
type WSProvider interface {
	PublicCLOBWS() (ws.Client, error)
}

// CLOBPriceFeed subscribes to Polymarket CLOB best bid/ask for a set of asset IDs.
type CLOBPriceFeed struct {
	poly   WSProvider
	onTick func(Tick)

	mu       sync.Mutex
	cancel   context.CancelFunc
	lastTick map[string]time.Time
}

func NewCLOBPriceFeed(poly WSProvider, onTick func(Tick)) *CLOBPriceFeed {
	return &CLOBPriceFeed{
		poly:     poly,
		onTick:   onTick,
		lastTick: make(map[string]time.Time),
	}
}

// Running reports whether a subscription loop is active.
func (f *CLOBPriceFeed) Running() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cancel != nil
}

// Stop cancels the active subscription context (if any).
func (f *CLOBPriceFeed) Stop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cancel != nil {
		f.cancel()
		f.cancel = nil
	}
}

// Start begins reading BBO for assetIDs until ctx is cancelled or Stop is called.
func (f *CLOBPriceFeed) Start(parent context.Context, assetIDs []string, debounceMs int) error {
	if len(assetIDs) == 0 {
		return nil
	}
	wsClient, err := f.poly.PublicCLOBWS()
	if err != nil {
		return err
	}
	f.Stop()
	streamCtx, cancel := context.WithCancel(parent)
	f.mu.Lock()
	f.cancel = cancel
	f.mu.Unlock()

	ch, err := wsClient.SubscribeBestBidAsk(streamCtx, assetIDs)
	if err != nil {
		cancel()
		f.mu.Lock()
		f.cancel = nil
		f.mu.Unlock()
		return err
	}
	go f.readLoop(streamCtx, ch, debounceMs)
	return nil
}

func (f *CLOBPriceFeed) readLoop(ctx context.Context, ch <-chan ws.BestBidAskEvent, debounceMs int) {
	defer func() {
		f.mu.Lock()
		if f.cancel != nil {
			f.cancel()
			f.cancel = nil
		}
		f.mu.Unlock()
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			f.handleEvent(ev, debounceMs)
		}
	}
}

func (f *CLOBPriceFeed) handleEvent(ev ws.BestBidAskEvent, debounceMs int) {
	bid, _ := strconv.ParseFloat(ev.BestBid, 64)
	ask, _ := strconv.ParseFloat(ev.BestAsk, 64)
	mid := 0.0
	if bid > 0 && ask > 0 {
		mid = (bid + ask) / 2
	} else if bid > 0 {
		mid = bid
	} else if ask > 0 {
		mid = ask
	}
	t := Tick{TokenID: ev.AssetID, Bid: bid, Ask: ask, Mid: mid, At: time.Now().UTC()}
	if f.onTick == nil {
		return
	}
	if debounceMs <= 0 {
		f.onTick(t)
		return
	}
	f.mu.Lock()
	last := f.lastTick[t.TokenID]
	if !last.IsZero() && time.Since(last) < time.Duration(debounceMs)*time.Millisecond {
		f.mu.Unlock()
		return
	}
	f.lastTick[t.TokenID] = t.At
	f.mu.Unlock()
	f.onTick(t)
}
