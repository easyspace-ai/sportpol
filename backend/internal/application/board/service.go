package board

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/GoPolymarket/polymarket-go-sdk/pkg/gamma"
	"liujie/backend/internal/config"
	"liujie/backend/internal/domain/ports"
	"liujie/backend/internal/models"
)

type Query struct {
	League   string
	Date     string // YYYY-MM-DD (local calendar per TzOffset)
	Status   string // active/live/all
	SeriesID string // Gamma series_id, default NBA 10345
	TzOffset int    // minutes, same convention as JS Date.getTimezoneOffset()
}

type cacheItem struct {
	expires time.Time
	data    []models.HomeMarketItem
}

type Service struct {
	poly  ports.PolymarketGateway
	teams []config.TeamMapping
	mu    sync.RWMutex
	cache map[string]cacheItem
}

func NewService(poly ports.PolymarketGateway, teams []config.TeamMapping) *Service {
	return &Service{
		poly:  poly,
		teams: teams,
		cache: make(map[string]cacheItem),
	}
}

func (s *Service) GetHomeMarkets(ctx context.Context, q Query) ([]models.HomeMarketItem, bool, error) {
	key := cacheKey(q)
	if data, ok := s.getCache(key); ok {
		return data, true, nil
	}

	markets, err := s.fetchAndAssemble(ctx, q)
	if err != nil {
		return nil, false, err
	}
	s.setCache(key, markets)
	return markets, false, nil
}

func (s *Service) fetchAndAssemble(ctx context.Context, q Query) ([]models.HomeMarketItem, error) {
	league := strings.ToUpper(strings.TrimSpace(q.League))
	if league == "" {
		league = "NBA"
	}
	if league == "NCAAB" {
		return []models.HomeMarketItem{}, nil
	}

	seriesID := strings.TrimSpace(q.SeriesID)
	if seriesID == "" {
		seriesID = "10345"
	}

	active := true
	closed := false
	asc := true
	limit := 100
	order := []string{"startDate"}
	events, err := s.poly.EventsAll(ctx, &gamma.EventsRequest{
		SeriesID:  seriesID,
		Limit:     &limit,
		Active:    &active,
		Closed:    &closed,
		Ascending: &asc,
		Order:     order,
	})
	if err != nil {
		return nil, err
	}

	type job struct {
		ev gamma.Event
		m  gamma.Market
	}
	var jobs []job
	for i := range events {
		ev := events[i]
		if !isRealMatchup(ev) {
			continue
		}
		ml, ok := pickMoneylineMarket(ev.Markets)
		if !ok {
			continue
		}
		tokens := ml.ParsedTokens()
		if len(tokens) != 2 {
			continue
		}
		tipISO := gameTipOffISO(ev, ml)
		if tipISO == "" {
			tipISO = eventGameTimeISO(ev)
		}
		if q.Date != "" {
			local, err := isoToLocalYmd(tipISO, q.TzOffset)
			if err != nil || local != q.Date {
				continue
			}
		}
		status := deriveStatus(tipISO, ev.EndDate)
		if !passesStatusFilter(status, q.Status) {
			continue
		}
		jobs = append(jobs, job{ev: ev, m: ml})
	}

	out := make([]models.HomeMarketItem, 0, len(jobs)*2)
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	var outMu sync.Mutex

	for _, jb := range jobs {
		ev, m := jb.ev, jb.m
		tokens := m.ParsedTokens()
		startISO := gameTipOffISO(ev, m)
		if startISO == "" {
			startISO = eventGameTimeISO(ev)
		}
		zhLine := chineseMatchupLine(s.teams, ev.Title)
		status := deriveStatus(startISO, ev.EndDate)

		for ti := range tokens {
			tok := tokens[ti]
			if tok.TokenID == "" {
				continue
			}
			otherID := ""
			for j := range tokens {
				if j != ti {
					otherID = tokens[j].TokenID
					break
				}
			}

			wg.Add(1)
			sem <- struct{}{}
			go func(ev gamma.Event, m gamma.Market, tok gamma.Token, otherID, startISO, status, zhLine string, ti int) {
				defer wg.Done()
				defer func() { <-sem }()

				quote, err := s.poly.GetQuote(ctx, tok.TokenID)
				if err != nil {
					return
				}
				bidDepth, askDepth, _ := s.poly.GetDepth(ctx, tok.TokenID)

				mid := quote.Midpoint
				if mid <= 0 {
					mid = gammaOutcomePrice(m, ti)
				}
				if mid <= 0 && tok.Price > 0 {
					mid = tok.Price
				}
				bestBid := quote.BestBid
				bestAsk := quote.BestAsk
				// 不要用市场级 m.BestBid / m.BestAsk / LastTradePrice 填两侧，否则会两条一模一样。
				if bestBid > 0 && bestAsk > 0 && bestAsk > bestBid {
					// keep CLOB
				} else if mid > 0 {
					bestBid = clamp01(mid - 0.005)
					bestAsk = clamp01(mid + 0.005)
					if bestAsk <= bestBid {
						bestAsk = clamp01(bestBid + 0.01)
					}
				}
				spread := bestAsk - bestBid
				if spread < 0 {
					spread = 0
				}

				tier := deriveTier(mid)
				outcomeLabel := strings.TrimSpace(tok.Outcome)
				qtext := strings.TrimSpace(ev.Title)
				if outcomeLabel != "" {
					qtext = fmt.Sprintf("%s · %s", ev.Title, outcomeLabel)
				}

				rowID := fmt.Sprintf("%s:%s", ev.ID, tok.TokenID)
				polyURL := ""
				if slug := strings.TrimSpace(ev.Slug); slug != "" {
					polyURL = "https://polymarket.com/event/" + slug
				}
				v24 := m.Volume24hr.InexactFloat64()
				if v24 == 0 {
					v24 = m.Volume.InexactFloat64()
				}
				item := models.HomeMarketItem{
					ID:              rowID,
					EventID:         ev.ID,
					Question:        qtext,
					League:          "NBA",
					StartTime:       startISO,
					YesTokenID:      tok.TokenID,
					NoTokenID:       otherID,
					OpenPrice:       mid,
					BestBid:         bestBid,
					BestAsk:         bestAsk,
					MidPrice:        mid,
					Spread:          spread,
					BidDepth:        bidDepth,
					AskDepth:        askDepth,
					Volume24h:       v24,
					PolymarketURL:   polyURL,
					ChineseSubtitle: zhLine,
					Tier:            tier,
					SuggestedAmount: 0,
					MarketID:        m.ID,
					ConditionID:     m.ConditionID,
					Status:          status,
				}

				outMu.Lock()
				out = append(out, item)
				outMu.Unlock()
			}(ev, m, tok, otherID, startISO, status, zhLine, ti)
		}
	}
	wg.Wait()

	sort.Slice(out, func(i, j int) bool {
		ti, ei := parseFlexibleTime(out[i].StartTime)
		tj, ej := parseFlexibleTime(out[j].StartTime)
		if ei != nil || ej != nil {
			return out[i].Question < out[j].Question
		}
		if !ti.Equal(tj) {
			return ti.Before(tj)
		}
		return out[i].Question < out[j].Question
	})

	return out, nil
}

func cacheKey(q Query) string {
	sid := strings.TrimSpace(q.SeriesID)
	if sid == "" {
		sid = "10345"
	}
	return fmt.Sprintf("%s|%s|%s|%s|%d",
		strings.ToUpper(q.League), q.Date, strings.ToLower(q.Status), sid, q.TzOffset)
}

func (s *Service) getCache(key string) ([]models.HomeMarketItem, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	it, ok := s.cache[key]
	if !ok || time.Now().After(it.expires) {
		return nil, false
	}
	cp := make([]models.HomeMarketItem, len(it.data))
	copy(cp, it.data)
	return cp, true
}

func (s *Service) setCache(key string, data []models.HomeMarketItem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := make([]models.HomeMarketItem, len(data))
	copy(cp, data)
	s.cache[key] = cacheItem{
		expires: time.Now().Add(3 * time.Second),
		data:    cp,
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func eventGameTimeISO(ev gamma.Event) string {
	return firstNonEmpty(ev.StartTime, ev.EventDate, ev.EndDate, ev.StartDate)
}

// gameTipOffISO matches nba-live-tracker (Gamma market.gameStartTime first), not market.StartDate
// (which is often listing/creation time and shows wrong wall-clock in the UI).
func gameTipOffISO(ev gamma.Event, m gamma.Market) string {
	return firstNonEmpty(
		m.GameStartTime,
		ev.StartTime,
		ev.EventDate,
		ev.EndDate,
		ev.StartDate,
	)
}

func normalizeEventTitle(title string) string {
	t := strings.TrimSpace(title)
	for _, suf := range []string{" NBA", " nba", " Nba"} {
		t = strings.TrimSuffix(t, suf)
	}
	return strings.TrimSpace(t)
}

// parseEventSides returns away, home per poly-nba-markets (away @ home; vs → away vs home).
func parseEventSides(title string) (away, home string) {
	t := normalizeEventTitle(title)
	low := strings.ToLower(t)
	if idx := strings.Index(low, " @ "); idx >= 0 {
		return strings.TrimSpace(t[:idx]), strings.TrimSpace(t[idx+3:])
	}
	sep := " vs. "
	if !strings.Contains(low, " vs. ") {
		sep = " vs "
	}
	parts := strings.SplitN(t, sep, 2)
	if len(parts) == 2 {
		return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	}
	return "", ""
}

func teamChineseShort(teams []config.TeamMapping, label string) string {
	if tm := config.MatchTeam(label, teams); tm != nil {
		return tm.ChineseName
	}
	return strings.TrimSpace(label)
}

func chineseMatchupLine(teams []config.TeamMapping, title string) string {
	away, home := parseEventSides(title)
	if away == "" || home == "" {
		return ""
	}
	return teamChineseShort(teams, away) + " vs " + teamChineseShort(teams, home)
}

func parseFlexibleTime(s string) (time.Time, error) {
	trim := strings.TrimSpace(s)
	if trim == "" {
		return time.Time{}, fmt.Errorf("empty time")
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.000Z",
		"2006-01-02T15:04:05Z",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, trim); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("parse time: %s", trim)
}

// isoToLocalYmd matches poly-nba-markets: localMs = t - tzOffsetMinutes * 60_000, then UTC y-m-d.
func isoToLocalYmd(iso string, tzOffsetMin int) (string, error) {
	t, err := parseFlexibleTime(iso)
	if err != nil {
		return "", err
	}
	ms := t.UnixMilli() - int64(tzOffsetMin)*60*1000
	ut := time.UnixMilli(ms).UTC()
	return ut.Format("2006-01-02"), nil
}

func isRealMatchup(ev gamma.Event) bool {
	title := strings.ToLower(ev.Title)
	isFmt := strings.Contains(title, " vs ") || strings.Contains(title, " vs. ") || strings.Contains(title, " @ ")
	return isFmt && ev.Active && !ev.Closed
}

func pickMoneylineMarket(markets []gamma.Market) (gamma.Market, bool) {
	var fallback gamma.Market
	haveFB := false
	for _, m := range markets {
		if !m.Active || m.Closed {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(m.SportsMarketType), "moneyline") {
			return m, true
		}
		if isPrimaryWinnerMarket(m.Question, m.Slug) {
			fallback = m
			haveFB = true
		}
	}
	return fallback, haveFB
}

func deriveStatus(startISO, endISO string) string {
	now := time.Now().UTC()
	start, err := parseFlexibleTime(startISO)
	if err != nil {
		return "PRE"
	}
	end := start.Add(4 * time.Hour)
	if endISO != "" {
		if p, e := parseFlexibleTime(endISO); e == nil {
			end = p
		}
	}
	if now.Before(start) {
		return "PRE"
	}
	if now.After(end) {
		return "FINAL"
	}
	return "LIVE"
}

func passesStatusFilter(status, filter string) bool {
	switch strings.ToLower(strings.TrimSpace(filter)) {
	case "", "active":
		return status == "PRE" || status == "LIVE"
	case "live":
		return status == "LIVE"
	case "all":
		return true
	default:
		return true
	}
}

func deriveTier(mid float64) *models.PriceTier {
	var t models.PriceTier
	switch {
	case mid >= 0.05 && mid <= 0.25:
		t = models.TierA
	case mid > 0.25 && mid <= 0.55:
		t = models.TierB
	case mid > 0.55 && mid <= 0.85:
		t = models.TierC
	default:
		return nil
	}
	return &t
}

func isPrimaryWinnerMarket(question, slug string) bool {
	q := strings.ToLower(question + " " + slug)
	excluded := []string{
		"spread", "total", "over", "under", "quarter", "1q", "2q", "3q", "4q", "half", "player",
	}
	for _, ex := range excluded {
		if strings.Contains(q, ex) && !strings.Contains(q, "thunder") {
			return false
		}
	}
	return true
}

func clamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

// parseGammaOutcomePrices parses Gamma market.outcomePrices (JSON array of strings or numbers).
func parseGammaOutcomePrices(m gamma.Market) []float64 {
	raw := strings.TrimSpace(m.OutcomePrices)
	if raw == "" {
		return nil
	}
	var asStrings []string
	if err := json.Unmarshal([]byte(raw), &asStrings); err == nil && len(asStrings) > 0 {
		out := make([]float64, len(asStrings))
		for i, s := range asStrings {
			v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
			if err == nil && v > 0 {
				out[i] = v
			}
		}
		return out
	}
	var asFloats []float64
	if err := json.Unmarshal([]byte(raw), &asFloats); err == nil && len(asFloats) > 0 {
		return asFloats
	}
	return nil
}

func gammaOutcomePrice(m gamma.Market, idx int) float64 {
	xs := parseGammaOutcomePrices(m)
	if idx >= 0 && idx < len(xs) {
		return xs[idx]
	}
	return 0
}
