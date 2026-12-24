// Command app is the your_spoti++ server: listening statistics of Spotify
// accounts, with a web UI and a Spotify MCP server.
//
//	app serve          HTTP server, trackers (default)
//	app migrate        run database migrations only
//	app import-mongo   copy data from the your_spotify MongoDB (MONGO_URI)
//	app healthcheck    exit 0 when the running server answers
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/config"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)

	cmd := "serve"
	args := os.Args[1:]
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := loadConfig()
	if err != nil {
		fail(log, "configuration", err)
	}

	switch cmd {
	case "serve":
		err = serve(ctx, cfg, log)
	case "migrate":
		err = migrate(ctx, cfg)
	case "import-mongo":
		err = importMongo(ctx, cfg, log, args)
	case "healthcheck":
		err = healthcheck(cfg)
	default:
		err = fmt.Errorf("unknown command %q (serve, migrate, import-mongo, healthcheck)", cmd)
	}
	if err != nil {
		fail(log, cmd, err)
	}
}

// loadConfig reads the configuration and puts the process into its time zone,
// which Go on its own would take as UTC when TZ is not set.
func loadConfig() (*config.Config, error) {
	cfg, err := config.Load()
	if err == nil {
		time.Local = cfg.Location
	}
	return cfg, err
}

func fail(log *slog.Logger, what string, err error) {
	log.Error(what+" failed", "err", err)
	os.Exit(1)
}

func migrate(ctx context.Context, cfg *config.Config) error {
	if cfg.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL is missing")
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	return db.Migrate(ctx, pool)
}
