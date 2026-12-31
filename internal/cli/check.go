package cli

import (
	"context"
	"errors"
	"flag"
	"io"

	"github.com/rprtr258/flatnotes/internal"
	"github.com/rprtr258/flatnotes/internal/config"
)

func Check(ctx context.Context, args []string, out, stderr io.Writer) error {
	flags := flag.NewFlagSet("check", flag.ContinueOnError)
	flags.SetOutput(stderr)
	external := flags.Bool("external", false, "check public HTTP(S) links")
	if err := flags.Parse(args); err != nil {
		return err
	}
	dir := config.New().DataPath
	switch flags.NArg() {
	case 0:
	case 1:
		dir = flags.Arg(0)
	default:
		return errors.New("usage: check [--external] [dir]")
	}
	app, err := internal.New(dir)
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
