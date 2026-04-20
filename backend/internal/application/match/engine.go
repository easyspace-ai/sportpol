package match

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/GoPolymarket/polymarket-go-sdk/pkg/gamma"
	"liujie/backend/internal/config"
	"liujie/backend/internal/domain/ports"
	"liujie/backend/internal/models"
)

type Engine struct {
	poly  ports.PolymarketGateway
	teams []config.TeamMapping
}

func NewEngine(poly ports.PolymarketGateway, teams []config.TeamMapping) *Engine {
	return &Engine{poly: poly, teams: teams}
}

func (e *Engine) ResolveNBAMarket(ctx context.Context, home, away string) (*models.ResolvedNBAMarket, error) {
	homeTeam := config.MatchTeam(home, e.teams)
	awayTeam := config.MatchTeam(away, e.teams)
	if homeTeam == nil || awayTeam == nil {
		return nil, fmt.Errorf("team mapping not found: home=%s away=%s", home, away)
	}

	// Layer 1: slug direct lookup.
	for _, slug := range buildSlugCandidates(homeTeam.ID, awayTeam.ID, time.Now()) {
		ev, err := e.poly.EventBySlug(ctx, slug)
		if err != nil || ev == nil || !ev.Active || ev.Closed {
			continue
		}
		if resolved := e.resolveFromEvent(ev, homeTeam, awayTeam); resolved != nil {
			return resolved, nil
		}
	}

	// Layer 2: broad nba events scan.
	active := true
	closed := false
	limit := 200
	events, err := e.poly.Events(ctx, &gamma.EventsRequest{
		Active:  &active,
		Closed:  &closed,
		Limit:   &limit,
		TagSlug: "nba",
	})
	if err != nil {
		return nil, err
	}
	for i := range events {
		ev := events[i]
		title := strings.ToLower(ev.Title + " " + ev.Slug)
		if !containsAny(title, homeTeam.PolyKeywords) || !containsAny(title, awayTeam.PolyKeywords) {
			continue
		}
		if resolved := e.resolveFromEvent(&ev, homeTeam, awayTeam); resolved != nil {
			return resolved, nil
		}
	}
	return nil, fmt.Errorf("no polymarket nba market found for %s vs %s", home, away)
}

func (e *Engine) resolveFromEvent(ev *gamma.Event, home, away *config.TeamMapping) *models.ResolvedNBAMarket {
	if ev == nil {
		return nil
	}
	for i := range ev.Markets {
		m := ev.Markets[i]
		q := strings.ToLower(m.Question)
		if !isWinnerMarket(q) {
			continue
		}
		tokens := m.ParsedTokens()
		if len(tokens) < 2 {
			continue
		}
		var homeToken, awayToken string
		var selections []models.NBAMarketSelection
		for _, t := range tokens {
			selections = append(selections, models.NBAMarketSelection{
				TokenID: t.TokenID,
				Outcome: t.Outcome,
				Price:   t.Price,
			})
			outcomeLower := strings.ToLower(t.Outcome)
			if teamMatchOutcome(outcomeLower, home) {
				homeToken = t.TokenID
			}
			if teamMatchOutcome(outcomeLower, away) {
				awayToken = t.TokenID
			}
		}
		if homeToken == "" || awayToken == "" {
			continue
		}

		return &models.ResolvedNBAMarket{
			EventID:     ev.ID,
			EventSlug:   ev.Slug,
			EventTitle:  ev.Title,
			MarketID:    m.ID,
			MarketSlug:  m.Slug,
			Question:    m.Question,
			HomeTeam:    home.ESPNName,
			AwayTeam:    away.ESPNName,
			HomeTokenID: homeToken,
			AwayTokenID: awayToken,
			Selections:  selections,
			Liquidity:   m.Liquidity.String(),
			Volume24h:   m.Volume24hr.String(),
		}
	}
	return nil
}

func buildSlugCandidates(homeID, awayID string, now time.Time) []string {
	home := strings.ToLower(homeID)
	away := strings.ToLower(awayID)
	dates := []time.Time{now, now.AddDate(0, 0, -1), now.AddDate(0, 0, 1)}
	out := make([]string, 0, 6)
	for _, d := range dates {
		ds := d.Format("2006-01-02")
		out = append(out, fmt.Sprintf("nba-%s-%s-%s", home, away, ds))
		out = append(out, fmt.Sprintf("nba-%s-%s-%s", away, home, ds))
	}
	return out
}

func containsAny(haystack string, keywords []string) bool {
	for _, k := range keywords {
		if strings.Contains(haystack, strings.ToLower(k)) {
			return true
		}
	}
	return false
}

func isWinnerMarket(questionLower string) bool {
	excluded := []string{
		"spread", "handicap", "points", "total", "over", "under",
		"quarter", "1q", "2q", "3q", "4q", "half", "1h", "2h", "more than", "less than", "beat by",
	}
	for _, e := range excluded {
		if strings.Contains(questionLower, e) && !strings.Contains(questionLower, "thunder") {
			return false
		}
	}
	return strings.Contains(questionLower, "vs") ||
		strings.Contains(questionLower, "winner") ||
		strings.Contains(questionLower, "win")
}

func teamMatchOutcome(outcomeLower string, team *config.TeamMapping) bool {
	keys := []string{team.PolymarketName, team.ID, team.ESPNAbbr}
	keys = append(keys, team.PolyKeywords...)
	for _, k := range keys {
		if strings.Contains(outcomeLower, strings.ToLower(k)) {
			return true
		}
	}
	return false
}
