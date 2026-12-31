package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/rprtr258/wildpaper/internal/cli"
	"github.com/rprtr258/wildpaper/internal/config"
	"github.com/rprtr258/wildpaper/internal/infra"
)

func run(ctx context.Context) error {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "query":
			return cli.Query(ctx, os.Args[2:], os.Stdout, os.Stderr)
		case "check":
			return cli.Check(ctx, os.Args[2:], os.Stdout, os.Stderr)
		}
	}
	return infra.Run(ctx, config.New())
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})

	if err := run(ctx); err != nil {
		log.Fatal().Err(err).Msg("app stopped")
	}
}
