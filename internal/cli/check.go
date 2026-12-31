package cli

import (
	"context"
	"errors"
	"flag"
	"io"

	"github.com/rprtr258/wildpaper/internal"
	"github.com/rprtr258/wildpaper/internal/config"
)

func Check(ctx context.Context, args []string, out, stderr io.Writer) error {
	flags := flag.NewFlagSet("check", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := config.DirFlag(flags)
	external := flags.Bool("external", false, "check public HTTP(S) links")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("usage: check [--dir PATH] [--external]")
	}
	app, err := internal.New(*dir)
	if err != nil {
		return err
	}
	defer app.Close()
	snapshot, err := app.Snapshot(ctx, *external)
	if err != nil {
		return err
	}
	_, err = io.WriteString(out, snapshot.Doctor())
	return err
}
