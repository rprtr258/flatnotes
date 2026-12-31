package main

import (
	"context"
	"errors"
	"flag"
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
	flags := flag.NewFlagSet("wp", flag.ContinueOnError)
	dir := config.DirFlag(flags)
	if err := flags.Parse(os.Args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("usage: wp [--dir PATH]")
	}
	return infra.Run(ctx, config.Config{DataPath: *dir})
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})

	if err := run(ctx); err != nil && !errors.Is(err, flag.ErrHelp) {
		log.Fatal().Err(err).Msg("app stopped")
	}
}
