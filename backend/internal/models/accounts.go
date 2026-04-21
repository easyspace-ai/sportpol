package models

// CreateAccountRequest is POST /api/accounts body.
type CreateAccountRequest struct {
	Label         string `json:"label"`
	EVMPrivateKey string `json:"evmPrivateKey" binding:"required"`
}

// AccountView is safe to return to the frontend (no secrets).
type AccountView struct {
	ID                 string  `json:"id"`
	Label              string  `json:"label"`
	EOAAddress         string  `json:"eoaAddress"`
	ProxyWalletAddress string  `json:"proxyWalletAddress,omitempty"`
	IsDefault          bool    `json:"isDefault"`
	USDCBalance        float64 `json:"usdcBalance"` // CLOB「现金」抵押余额（美元，已按 micro-USDC 换算）
	PortfolioValueUSDC float64 `json:"portfolioValue"`
	BalanceNote        string  `json:"balanceNote"`
	HasCLOBCredentials bool    `json:"hasClobCredentials"`
}

// AccountsListResponse is GET /api/accounts.
type AccountsListResponse struct {
	DefaultID string        `json:"defaultId"`
	Accounts  []AccountView `json:"accounts"`
}
