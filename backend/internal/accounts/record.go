package accounts

import (
	"strings"

	"github.com/ethereum/go-ethereum/crypto"
)

// Record is one trading identity persisted on disk (LAN-only; treat file as secret).
// JSON follows derived-credentials style (see data/derived-credentials.json) plus internal id.
type Record struct {
	ID                 string `json:"id"`
	AccountID          int    `json:"account_id"`
	Label              string `json:"name,omitempty"`
	EVMPrivateKey      string `json:"evm_private_key"`
	EOAAddress         string `json:"eoa_address,omitempty"`
	ProxyWalletAddress string `json:"proxy_address,omitempty"`
	APIKey             string `json:"api_key,omitempty"`
	APISecret          string `json:"api_secret,omitempty"`
	Passphrase         string `json:"api_passphrase,omitempty"`
	DerivedAt          string `json:"derived_at,omitempty"`
}

// NormalizePrivateKeyHex trims and normalizes hex (0x + lowercase) for EVM private keys.
func NormalizePrivateKeyHex(s string) string {
	return normalizeHexKey(s)
}

func normalizeHexKey(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.TrimPrefix(strings.TrimPrefix(s, "0x"), "0X")
	return "0x" + strings.ToLower(s)
}

// DeriveEOA computes checksummed EOA from hex private key.
func DeriveEOA(hexKey string) (string, error) {
	h := normalizeHexKey(hexKey)
	key, err := crypto.HexToECDSA(strings.TrimPrefix(h, "0x"))
	if err != nil {
		return "", err
	}
	return crypto.PubkeyToAddress(key.PublicKey).Hex(), nil
}

func (r *Record) HasCLOBCreds() bool {
	return strings.TrimSpace(r.APIKey) != "" &&
		strings.TrimSpace(r.APISecret) != "" &&
		strings.TrimSpace(r.Passphrase) != ""
}

// BalanceHolder returns the Polygon address used for USDC.e balance reads.
// ProxyWalletAddress stores the Polymarket Gnosis Safe (funder), same convention as zengpol / official clients.
func (r *Record) BalanceHolder() string {
	if a := strings.TrimSpace(r.ProxyWalletAddress); a != "" {
		return a
	}
	return strings.TrimSpace(r.EOAAddress)
}
