package httpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"golang.org/x/sync/errgroup"
	"liujie/backend/internal/models"
)

const maxHomeTickTokens = 160

var boardUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 8192,
	CheckOrigin: func(_ *http.Request) bool {
		return true
	},
}

// PostHomeTicks returns CLOB best bid/ask/mid for many outcome tokens in one round-trip (parallel GetQuote).
func (h *Handler) PostHomeTicks(c *gin.Context) {
	var req struct {
		TokenIDs []string `json:"tokenIds"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json body"})
		return
	}
	ids := dedupeNonEmptyTokenIDs(req.TokenIDs)
	if len(ids) > maxHomeTickTokens {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("max %d token ids", maxHomeTickTokens)})
		return
	}
	if len(ids) == 0 {
		c.JSON(http.StatusOK, gin.H{"quotes": map[string]models.Quote{}})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 12*time.Second)
	defer cancel()
	quotes, err := h.batchQuotes(ctx, ids)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"quotes": quotes})
}

// BoardWebSocket: client sends first text message `{"tokenIds":["..."]}`, then receives ~every 2s
// `{"type":"ticks","quotes":{ tokenId: Quote }, "timestamp": "..."}`.
func (h *Handler) BoardWebSocket(c *gin.Context) {
	conn, err := boardUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	_, msg, err := conn.ReadMessage()
	if err != nil {
		return
	}
	var sub struct {
		TokenIDs []string `json:"tokenIds"`
	}
	if err := json.Unmarshal(msg, &sub); err != nil {
		return
	}
	ids := dedupeNonEmptyTokenIDs(sub.TokenIDs)
	if len(ids) == 0 || len(ids) > maxHomeTickTokens {
		return
	}

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	writeTicks := func() bool {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		quotes, err := h.batchQuotes(ctx, ids)
		cancel()
		if err != nil {
			_ = conn.WriteJSON(gin.H{"type": "error", "error": err.Error()})
			return false
		}
		payload := gin.H{
			"type":      "ticks",
			"quotes":    quotes,
			"timestamp": time.Now().UTC().Format(time.RFC3339),
		}
		_ = conn.SetWriteDeadline(time.Now().Add(8 * time.Second))
		if err := conn.WriteJSON(payload); err != nil {
			return false
		}
		return true
	}

	if !writeTicks() {
		return
	}
	for {
		<-ticker.C
		if !writeTicks() {
			return
		}
	}
}

func (h *Handler) batchQuotes(ctx context.Context, ids []string) (map[string]models.Quote, error) {
	out := make(map[string]models.Quote)
	var mu sync.Mutex
	eg, ctx := errgroup.WithContext(ctx)
	eg.SetLimit(14)
	for _, id := range ids {
		id := id
		eg.Go(func() error {
			q, err := h.d.Poly.GetQuote(ctx, id)
			if err != nil {
				return nil
			}
			mu.Lock()
			out[id] = q
			mu.Unlock()
			return nil
		})
	}
	if err := eg.Wait(); err != nil {
		return nil, err
	}
	return out, nil
}

func dedupeNonEmptyTokenIDs(ids []string) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
