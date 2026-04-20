package main

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"liujie/backend/internal/application/board"
	"liujie/backend/internal/application/match"
	"liujie/backend/internal/config"
	"liujie/backend/internal/delivery/httpserver"
	"liujie/backend/internal/infrastructure/polymarket"
	"liujie/backend/internal/monitor"
	"liujie/backend/internal/platform/logging"
	"liujie/backend/internal/positions"
	"liujie/backend/internal/realtime"
	"liujie/backend/internal/store"
	"liujie/backend/internal/trading"
)

func main() {
	_ = godotenv.Load()
	cfg := config.Load()

	logMgr, err := logging.Init(cfg.Logging)
	if err != nil {
		panic("logging: " + err.Error())
	}
	defer func() { _ = logMgr.Close() }()
	gin.DefaultWriter = logMgr.Writer()
	gin.DefaultErrorWriter = logMgr.Writer()
	if !strings.EqualFold(cfg.Logging.Level, "DEBUG") {
		gin.SetMode(gin.ReleaseMode)
	}

	teams, err := config.LoadTeamMappings()
	if err != nil {
		slog.Error("load team mappings", "err", err)
		panic(err)
	}

	polySvc, err := polymarket.NewService(cfg)
	if err != nil {
		slog.Error("init polymarket", "err", err)
		panic(err)
	}

	matchEngine := match.NewEngine(polySvc, teams)
	boardSvc := board.NewService(polySvc, teams)
	memStore := store.NewMemoryStore()
	tradingSvc := trading.NewService(polySvc, memStore)
	posStore := positions.NewStore()
	hub := realtime.NewHub()
	coord := monitor.NewCoordinator(polySvc, posStore, tradingSvc, hub)

	deps := &httpserver.Deps{
		Board:   boardSvc,
		Match:   matchEngine,
		Poly:    polySvc,
		Trading: tradingSvc,
		Pos:     posStore,
		Monitor: coord,
		Hub:     hub,
	}
	router := httpserver.NewRouter(deps)

	addr := ":" + strconv.Itoa(cfg.Port)
	slog.Info("server_start",
		"addr", addr,
		"log_level", cfg.Logging.Level,
		"log_format", cfg.Logging.Format,
		"log_console", cfg.Logging.Console,
		"log_file", cfg.Logging.FilePath,
	)
	if err := http.ListenAndServe(addr, router); err != nil {
		slog.Error("server_exit", "err", err)
		panic(err)
	}
}
