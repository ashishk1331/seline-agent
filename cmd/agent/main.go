package main

import (
	"context"
	"os/signal"
	"syscall"

	"github.com/ashishk1331/seline-agent/internal/chatclient"
	"github.com/ashishk1331/seline-agent/internal/config"
	"github.com/ashishk1331/seline-agent/internal/contextmgr"
	"github.com/ashishk1331/seline-agent/internal/database"
	"github.com/ashishk1331/seline-agent/internal/gateway"
	"github.com/ashishk1331/seline-agent/internal/llm"
	"github.com/ashishk1331/seline-agent/internal/logging"
	"github.com/ashishk1331/seline-agent/internal/prompts"
	"github.com/ashishk1331/seline-agent/internal/tools"
	"github.com/ashishk1331/seline-agent/internal/wsclient"
	"github.com/joho/godotenv"
	_ "turso.tech/database/tursogo"
)

func main() {

	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		logging.Log.Fatal("configuration error", "err", err)
	}
	cfg.Print()

	prompt := prompts.New(cfg)
	status := gateway.NewStatus()
	registry := tools.NewRegistry(cfg, status)
	chatClient := chatclient.NewClient(cfg, registry.Payload())

	db, err := database.Open(cfg.DatabasePath)
	if err != nil {
		logging.Log.Fatal("failed to initialize database", "err", err)
	}
	defer db.Close()

	repos := database.InitRepositories(db)

	ctxmgr, err := contextmgr.New(cfg, prompt, chatClient, repos)
	if err != nil {
		logging.Log.Fatal("failed to initialize context manager", "err", err)
	}

	agent := llm.NewAgent(ctxmgr, chatClient, registry, cfg)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if cfg.RouterWSURL != "" {
		client := wsclient.New(cfg, agent)
		if err := client.Run(ctx); err != nil {
			logging.Log.Fatal("ws client error", "err", err)
		}
		return
	}

	gw := gateway.New(cfg, agent, ctxmgr, status, chatClient)
	if err := gw.Run(ctx); err != nil {
		logging.Log.Fatal("gateway error", "err", err)
	}
}
