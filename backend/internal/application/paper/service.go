package paper

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"liujie/backend/internal/domain/ports"
	"liujie/backend/internal/models"
	"liujie/backend/internal/positions"
)

// Service resolves Polymarket event URLs and registers paper positions.
type Service struct {
	poly ports.PolymarketGateway
	pos  *positions.Store
}

func NewService(poly ports.PolymarketGateway, pos *positions.Store) *Service {
	return &Service{poly: poly, pos: pos}
}

// EventSlugFromPolymarketURL extracts the Gamma event slug from Polymarket URLs, e.g.:
//   https://polymarket.com/event/my-slug
//   https://polymarket.com/sports/atp/atp-rocha-choinsk-2026-04-20  (last path segment)
func EventSlugFromPolymarketURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("url is required")
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", fmt.Errorf("invalid url: %w", err)
	}
	host := strings.ToLower(strings.TrimPrefix(u.Host, "www."))
	if host != "polymarket.com" {
		return "", errors.New("url host must be polymarket.com")
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	var nonEmpty []string
	for _, seg := range segs {
		if seg != "" {
			nonEmpty = append(nonEmpty, seg)
		}
	}
	for i := 0; i < len(nonEmpty)-1; i++ {
		if nonEmpty[i] == "event" && nonEmpty[i+1] != "" {
			return nonEmpty[i+1], nil
		}
	}
	// Sports (and similar) pages: /sports/<sport>/<event-slug>
	if len(nonEmpty) >= 2 && nonEmpty[0] == "sports" {
		last := nonEmpty[len(nonEmpty)-1]
		if last != "" {
			return last, nil
		}
	}
	return "", errors.New("path must be /event/{slug} or /sports/.../{slug}")
}

// Resolve loads event metadata for the paper test tab outcome picker.
func (s *Service) Resolve(ctx context.Context, pageURL string) (models.PaperResolveResponse, error) {
	slug, err := EventSlugFromPolymarketURL(pageURL)
	if err != nil {
		return models.PaperResolveResponse{}, err
	}
	ev, err := s.poly.EventBySlug(ctx, slug)
	if err != nil {
		return models.PaperResolveResponse{}, err
	}
	if ev == nil {
		return models.PaperResolveResponse{}, errors.New("event not found")
	}
	out := models.PaperResolveResponse{
		Slug:    ev.Slug,
		EventID: ev.ID,
		Title:   ev.Title,
	}
	for _, m := range ev.Markets {
		toks := m.ParsedTokens()
		if len(toks) == 0 {
			continue
		}
		rm := models.PaperResolvedMarket{
			MarketID: m.ID,
			Question: m.Question,
		}
		for _, t := range toks {
			if strings.TrimSpace(t.TokenID) == "" {
				continue
			}
			rm.Outcomes = append(rm.Outcomes, models.PaperOutcomeRef{
				TokenID: t.TokenID,
				Outcome: t.Outcome,
			})
		}
		if len(rm.Outcomes) > 0 {
			out.Markets = append(out.Markets, rm)
		}
	}
	if len(out.Markets) == 0 {
		return models.PaperResolveResponse{}, errors.New("event has no markets with CLOB tokens")
	}
	return out, nil
}

// SimulateBuy registers a paper position from USDC notional at the current CLOB ask-side price.
func (s *Service) SimulateBuy(ctx context.Context, req models.PaperSimulateBuyRequest) (*positions.Position, error) {
	if strings.TrimSpace(req.MarketID) == "" || strings.TrimSpace(req.TokenID) == "" {
		return nil, errors.New("marketId and tokenId are required")
	}
	if req.Usdc <= 0 {
		return nil, errors.New("usdc must be > 0")
	}
	q, err := s.poly.GetQuote(ctx, req.TokenID)
	if err != nil {
		return nil, err
	}
	entry := q.BuyPrice
	if entry <= 0 {
		entry = q.BestAsk
	}
	if entry <= 0 {
		entry = q.Midpoint
	}
	if entry <= 0 {
		return nil, errors.New("could not derive entry price from quote")
	}
	shares := req.Usdc / entry
	if shares <= 0 {
		return nil, errors.New("computed shares must be > 0")
	}
	cost := shares * entry
	p := positions.Position{
		MarketID:         req.MarketID,
		EventID:          req.EventID,
		TokenID:          req.TokenID,
		Shares:           shares,
		AvgEntryPrice:    entry,
		CostUSDC:         cost,
		StopTrailPct:     req.StopTrailPct,
		State:            positions.StateOpen,
		HighWaterMark:    entry,
		MonitoringActive: req.Arm,
		Paper:            true,
	}
	out := s.pos.Upsert(p)
	return out, nil
}
