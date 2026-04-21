package accounts

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/GoPolymarket/polymarket-go-sdk/pkg/auth"
	"github.com/ethereum/go-ethereum/common"
)

// legacyFilePayload matches older data/accounts.json before derived-credentials layout.
type legacyFilePayload struct {
	DefaultID string         `json:"defaultId"`
	Accounts  []legacyRecord `json:"accounts"`
}

type legacyRecord struct {
	ID                 string `json:"id"`
	Label              string `json:"label"`
	EVMPrivateKey      string `json:"evmPrivateKey"`
	APIKey             string `json:"apiKey"`
	APISecret          string `json:"apiSecret"`
	Passphrase         string `json:"passphrase"`
	ProxyWalletAddress string `json:"proxyWalletAddress"`
	EOAAddress         string `json:"eoaAddress"`
}

func migrateLegacyPayload(b []byte) (filePayload, bool, error) {
	var leg legacyFilePayload
	if err := json.Unmarshal(b, &leg); err != nil {
		return filePayload{}, false, err
	}
	if len(leg.Accounts) == 0 {
		return filePayload{}, false, nil
	}
	// Heuristic: old files used camelCase evmPrivateKey
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(b, &probe); err != nil {
		return filePayload{}, false, err
	}
	rawAccts, ok := probe["accounts"]
	if !ok {
		return filePayload{}, false, nil
	}
	var arr []map[string]json.RawMessage
	if err := json.Unmarshal(rawAccts, &arr); err != nil || len(arr) == 0 {
		return filePayload{}, false, nil
	}
	if _, old := arr[0]["evmPrivateKey"]; !old {
		return filePayload{}, false, nil
	}

	out := filePayload{
		Schema:    schemaDerivedCredentialsV1,
		DefaultID: leg.DefaultID,
		Accounts:  make([]Record, 0, len(leg.Accounts)),
	}
	for i, lr := range leg.Accounts {
		pk := normalizeHexKey(lr.EVMPrivateKey)
		eoa := strings.TrimSpace(lr.EOAAddress)
		if eoa2, err := DeriveEOA(pk); err == nil {
			eoa = eoa2
		}
		proxy := strings.TrimSpace(lr.ProxyWalletAddress)
		if proxy == "" && eoa != "" {
			addr := common.HexToAddress(eoa)
			if p, err := auth.DeriveSafeWallet(addr); err == nil {
				proxy = p.Hex()
			}
		}
		out.Accounts = append(out.Accounts, Record{
			ID:                 lr.ID,
			AccountID:          i,
			Label:              lr.Label,
			EVMPrivateKey:      pk,
			APIKey:             lr.APIKey,
			APISecret:          lr.APISecret,
			Passphrase:         lr.Passphrase,
			ProxyWalletAddress: proxy,
			EOAAddress:         eoa,
			DerivedAt:          time.Now().Local().Format(time.RFC3339Nano),
		})
	}
	return out, true, nil
}
