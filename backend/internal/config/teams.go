package config

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed teams.json
var teamsJSON []byte

type TeamMapping struct {
	ID            string   `json:"id"`
	ESPNID        string   `json:"espnId"`
	ESPNName      string   `json:"espnName"`
	ESPNAbbr      string   `json:"espnAbbr"`
	ChineseName   string   `json:"chineseName"`
	PolymarketName string  `json:"polymarketName"`
	PolyKeywords  []string `json:"polyKeywords"`
}

func LoadTeamMappings() ([]TeamMapping, error) {
	var teams []TeamMapping
	if err := json.Unmarshal(teamsJSON, &teams); err != nil {
		return nil, fmt.Errorf("decode teams config: %w", err)
	}
	return teams, nil
}

func MatchTeam(input string, teams []TeamMapping) *TeamMapping {
	n := strings.ToLower(strings.TrimSpace(input))
	for i := range teams {
		t := teams[i]
		candidates := []string{
			t.ID, t.ESPNAbbr, t.ESPNName, t.ChineseName, t.PolymarketName,
		}
		candidates = append(candidates, t.PolyKeywords...)
		for _, c := range candidates {
			k := strings.ToLower(strings.TrimSpace(c))
			if k == "" {
				continue
			}
			if n == k || strings.Contains(n, k) || strings.Contains(k, n) {
				return &t
			}
		}
	}
	return nil
}
