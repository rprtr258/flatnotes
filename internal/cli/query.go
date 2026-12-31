package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/rprtr258/wildpaper/internal"
	"github.com/rprtr258/wildpaper/internal/config"
	"github.com/rprtr258/wildpaper/internal/query"
)

func Query(ctx context.Context, args []string, out, stderr io.Writer) error {
	usage := errors.New("usage: wildpaper query 'from notes' [--dir PATH] [--note TITLE] [--format text|json]")
	if len(args) == 0 {
		return usage
	}
	flags := flag.NewFlagSet("query", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("dir", config.New().DataPath, "data directory")
	title := flags.String("note", "", "current note title")
	format := flags.String("format", "text", "text or json")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 || (*format != "text" && *format != "json") {
		return usage
	}
	app, err := internal.New(*dir)
	if err != nil {
		return err
	}
	defer app.Close()
	if issues := app.Configuration().Issues; len(issues) > 0 {
		fmt.Fprintln(stderr, "CONFIG.md: using defaults:", issues[0].Message)
	}
	snapshot, err := app.Snapshot(ctx, false)
	if err != nil {
		return err
	}
	result, err := query.Run(args[0], snapshot.Tables, *title)
	if err != nil {
		return err
	}
	if *format == "json" {
		return json.NewEncoder(out).Encode(result)
	}
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	for _, group := range result.Groups {
		if group.Key != nil {
			fmt.Fprintln(w, group.Key)
		}
		for _, col := range result.Columns {
			fmt.Fprintf(w, "%s\t", col)
		}
		fmt.Fprintln(w)
		for _, row := range group.Rows {
			for _, col := range result.Columns {
				fmt.Fprintf(w, "%v\t", row[col])
			}
			fmt.Fprintln(w)
		}
	}
	if result.Truncated {
		fmt.Fprintln(stderr, "Result truncated")
	}
	return w.Flush()
}
