package accounts

import (
	"strconv"
	"strings"
)

// ParseCollateralBalanceUSDC parses CLOB collateral balance strings like zengpol:
// integer strings without a decimal point are micro-USDC (6 decimals); strings with "." pass through as float dollars.
func ParseCollateralBalanceUSDC(raw string) float64 {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	if strings.Contains(s, ".") {
		v, _ := strconv.ParseFloat(s, 64)
		return v
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		return float64(v) / 1e6
	}
	v, _ := strconv.ParseFloat(s, 64)
	return v
}
