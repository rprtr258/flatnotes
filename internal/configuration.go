package internal

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rprtr258/wildpaper/internal/config"
	"github.com/rprtr258/wildpaper/internal/query"
)

//go:embed config/index.md
var guide string

//go:embed config/CHEATSHEET.md
var cheatsheet string

type InvalidConfig struct {
	Issues []config.Issue `json:"issues"`
}

func (e *InvalidConfig) Error() string { return "Invalid CONFIG.md: " + e.Issues[0].Message }

func validateConfig(title, content string) error {
	if title == "CONFIG" {
		if _, issues := config.Parse(content); len(issues) > 0 {
			return &InvalidConfig{issues}
		}
	}
	return nil
}

// Caller holds app.mu. A bad external edit may change diagnostics, but never
// replaces the last known good settings in this process.
func (app *App) applyConfig(content string) {
	if app.settings.Issues != nil && content == app.configSource {
		return
	}
	state := config.Resolve(content)
	if len(state.Issues) > 0 {
		state.Fallback = "defaults"
		if app.settings.Fallback == "previous" || len(app.settings.Sources) > 0 {
			state.Settings = app.settings.Settings
			state.Sources = app.settings.Sources
			state.Fallback = "previous"
		}
	}
	app.settings = state
	app.configSource = content
}

func (app *App) Configuration() config.State {
	app.mu.Lock()
	defer app.mu.Unlock()
	return app.configuration()
}

func (app *App) configuration() config.State {
	n := Note{Title: "CONFIG", NotesDir: app.Dir}
	_, err := n.LastModified()
	var content string
	if err == nil {
		content, err = n.GetContent()
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		state := app.settings
		state.Fallback = "previous"
		state.Issues = []config.Issue{{Line: 1, Column: 1, Message: err.Error()}}
		return state
	}
	app.applyConfig(content)
	return app.settings
}

func isSystemTitle(title string) bool { return title == ".meta" || strings.HasPrefix(title, ".meta/") }

func (app *App) systemNote(title string) (NoteContentResponseModel, error) {
	var content string
	switch title {
	case ".meta/docs/index":
		content = guide
	case ".meta/docs/CONFIG":
		schema, err := yaml.Marshal(config.Schema())
		if err != nil {
			return NoteContentResponseModel{}, err
		}
		defaults, _ := yaml.Marshal(config.Defaults())
		content = "# Configuration\n\nWildPaper works without a configuration file. A root [CONFIG.md](/note/CONFIG) lets you customize this workspace, for example by opening a dashboard at startup or showing line numbers.\n\n" +
			"## Example\n\nA block like this opens the Projects/Overview note at startup. All other settings keep their defaults.\n\n```yaml config\nui:\n  home: Projects/Overview\n```\n\n" +
			"Only top-level `yaml config` blocks affect settings. Regular Markdown between blocks can explain your choices. Later blocks override earlier values, replacing lists in full. Removing an override restores its default.\n\n" +
			"Valid edits save automatically. An underline marks an invalid setting, and the previous configuration stays active. [Active settings](/note/.meta/CONFIG.resolved) shows the result with links to your overrides.\n\n" +
			"## Defaults\n\n```yaml\n" + string(defaults) + "```\n\n## Schema\n\nThe schema describes accepted keys and values. WildPaper uses it for suggestions in the editor. It is also available as [JSON](/api/config/schema).\n\n```yaml\n" + string(schema) + "```\n"
	case ".meta/docs/QUERY":
		content = query.Docs
	case ".meta/CHEATSHEET":
		content = cheatsheet
	case ".meta/CONFIG.resolved":
		state := app.Configuration()
		var settings yaml.Node
		if err := settings.Encode(state.Settings); err != nil {
			return NoteContentResponseModel{}, err
		}
		annotateSettings(&settings, "", state.Sources)
		values, err := yaml.Marshal(&settings)
		if err != nil {
			return NoteContentResponseModel{}, err
		}
		var b strings.Builder
		b.WriteString("# Active configuration\n\n")
		if state.Fallback != "" {
			fmt.Fprintf(&b, "> Invalid CONFIG.md. Using %s settings.\n\n", state.Fallback)
			for _, issue := range state.Issues {
				fmt.Fprintf(&b, "- Line %d: %s\n", issue.Line, issue.Message)
			}
		}
		fmt.Fprintf(&b, "\n```yaml\n%s```\n", values)
		content = b.String()
	case ".meta/DOCTOR":
		snapshot, err := app.Snapshot(context.Background(), false)
		if err != nil {
			return NoteContentResponseModel{}, err
		}
		content = snapshot.Doctor()
	case ".meta/TAGS":
		return app.tagIndex(title)
	default:
		return NoteContentResponseModel{}, ErrNotFound
	}
	return NoteContentResponseModel{NoteResponseModel: NoteResponseModel{Title: title}, Content: content}, nil
}

func annotateSettings(node *yaml.Node, prefix string, sources map[string]int) {
	if node.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i]
		name := prefix + key.Value
		if line, ok := sources[name]; ok {
			key.HeadComment = fmt.Sprintf("# [CONFIG.md:%d](/note/CONFIG#L%d)", line, line)
		}
		annotateSettings(node.Content[i+1], name+".", sources)
	}
}
