package config

import (
	"os"
	"strconv"
	"strings"
)

// Logging holds slog output and level settings (env: LOG_*).
type Logging struct {
	Level    string // DEBUG, INFO, WARN, ERROR (default INFO)
	Format   string // text | json (default text)
	Console  bool   // LOG_CONSOLE (default true)
	FilePath string // LOG_FILE — empty disables file output
}

type Config struct {
	Port int

	Logging Logging

	// AccountsFile is JSON path for trading accounts (relative to process cwd unless absolute).
	AccountsFile string
	// PositionsFile persists open positions + risk config (JSON). Set to "-" for memory-only.
	PositionsFile string
	// PolygonRPCURL optional JSON-RPC endpoint for USDC.e balance reads (e.g. https://polygon-rpc.com).
	PolygonRPCURL string

	PolymarketGammaURL string
	PolymarketCLOBURL  string
	PolymarketHTTPProxy string
	PolymarketWSProxy  string

	PolymarketPK         string
	PolymarketAPIKey     string
	PolymarketAPISecret  string
	PolymarketPassphrase string
	PolymarketChainID    int64
}

func Load() Config {
	return Config{
		Port: getEnvInt("PORT", 8080),
		AccountsFile: getEnv(
			"ACCOUNTS_FILE",
			"data/derived-credentials.json",
		),
		PositionsFile: getEnv(
			"POSITIONS_FILE",
			"data/positions-state.json",
		),
		PolygonRPCURL: strings.TrimSpace(getEnv("POLYGON_RPC_URL", "")),
		Logging: Logging{
			Level:    strings.ToUpper(strings.TrimSpace(getEnv("LOG_LEVEL", "INFO"))),
			Format:   strings.ToLower(strings.TrimSpace(getEnv("LOG_FORMAT", "text"))),
			Console:  getEnvBool("LOG_CONSOLE", true),
			FilePath: strings.TrimSpace(os.Getenv("LOG_FILE")),
		},
		PolymarketGammaURL:  getEnv("POLYMARKET_GAMMA_API_URL", "https://gamma-api.polymarket.com"),
		PolymarketCLOBURL:   getEnv("POLYMARKET_CLOB_API_URL", "https://clob.polymarket.com"),
		PolymarketHTTPProxy: normalizeProxy(
			getEnv("POLYMARKET_HTTP_PROXY", getEnv("HTTP_PROXY", "")),
		),
		PolymarketWSProxy: normalizeProxy(
			getEnv("POLYMARKET_WS_PROXY", getEnv("POLYMARKET_HTTP_PROXY", getEnv("HTTPS_PROXY", ""))),
		),
		PolymarketPK:        os.Getenv("POLYMARKET_PK"),
		PolymarketAPIKey:    os.Getenv("POLYMARKET_API_KEY"),
		PolymarketAPISecret: os.Getenv("POLYMARKET_API_SECRET"),
		PolymarketPassphrase: os.Getenv(
			"POLYMARKET_API_PASSPHRASE",
		),
		PolymarketChainID: int64(getEnvInt("POLYMARKET_CHAIN_ID", 137)),
	}
}

func normalizeProxy(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") || strings.HasPrefix(v, "socks5://") {
		return v
	}
	return "http://" + v
}

func getEnv(key, fallback string) string {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	return v
}

func getEnvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func getEnvBool(key string, fallback bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if v == "" {
		return fallback
	}
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}
