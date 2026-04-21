package accounts

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
)

const polygonUSDCE = "0x2791Bca1f2de4661ED88A30C99A7a9449Aa84174"

// FetchUSDCBalance returns USDC.e balance on Polygon for holder (6 decimals). Empty rpcURL skips RPC.
func FetchUSDCBalance(rpcURL, holder string) (float64, string, error) {
	rpcURL = strings.TrimSpace(rpcURL)
	holder = strings.TrimSpace(holder)
	if rpcURL == "" || holder == "" {
		return 0, "未配置 POLYGON_RPC_URL 或地址为空", nil
	}
	if !common.IsHexAddress(holder) {
		return 0, "地址格式无效", fmt.Errorf("invalid address")
	}
	addr := common.HexToAddress(holder)
	padded := make([]byte, 32)
	copy(padded[12:], addr.Bytes())
	data := "0x70a08231" + hex.EncodeToString(padded)

	body := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "eth_call",
		"params": []any{
			map[string]string{
				"to":   polygonUSDCE,
				"data": data,
			},
			"latest",
		},
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return 0, "", err
	}

	client := &http.Client{Timeout: 12 * time.Second}
	req, err := http.NewRequest(http.MethodPost, rpcURL, bytes.NewReader(raw))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Sprintf("RPC 请求失败: %v", err), err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, "", err
	}

	var out struct {
		Result string `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return 0, "解析 RPC 响应失败", err
	}
	if out.Error != nil {
		return 0, out.Error.Message, fmt.Errorf("rpc error: %s", out.Error.Message)
	}
	hexVal := strings.TrimSpace(out.Result)
	if hexVal == "" || hexVal == "0x" {
		return 0, "链上", nil
	}
	n := new(big.Int)
	if _, ok := n.SetString(strings.TrimPrefix(hexVal, "0x"), 16); !ok {
		return 0, "无法解析余额", fmt.Errorf("balance hex")
	}
	// 6 decimals
	f := new(big.Float).Quo(new(big.Float).SetInt(n), big.NewFloat(1e6))
	v, _ := f.Float64()
	return v, "链上 Polygon USDC.e", nil
}
