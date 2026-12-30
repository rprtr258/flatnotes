package healthcheck

import (
	"fmt"

	"github.com/rprtr258/fun"

	"github.com/rprtr258/flatnotes/internal"
)

type diagnostic struct {
	note       string
	text       string
	group      string
	diagnostic string
}

// Run executes all health checks and prints results to stdout.
// Intended to be extended with more checks over time; each check is a
// function that prints its findings to the terminal.
func Run(app *internal.App) {
	diagnostics := checkNoteLinks(app.Notes, app.Dir).Slice()
	for note, findings := range fun.GroupBy(func(d diagnostic) string {
		return d.note
	}, diagnostics...) {
		fmt.Println(note)
		for _, x := range findings {
			fmt.Printf("%s[%s]: %s\n", x.group, x.diagnostic, x.text)
		}
	}
}
