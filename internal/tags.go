package internal

import (
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/rprtr258/fun/set"
)

func (app *App) tagIndex(title string) (NoteContentResponseModel, error) {
	app.mu.Lock()
	snapshot, err := app.catalog.Scan(app.Dir)
	app.mu.Unlock()
	if err != nil {
		return NoteContentResponseModel{}, err
	}

	escapeLabel := strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]")
	pages := map[string][]string{}
	for _, note := range snapshot.Tables["notes"] {
		name := note["title"].(string)
		parts := strings.Split(name, "/")
		for i, part := range parts {
			parts[i] = url.PathEscape(part)
		}
		label := escapeLabel.Replace(name)
		link := fmt.Sprintf("- [%s](/note/%s)\n", label, strings.Join(parts, "/"))
		tags := slices.Clone(note["tags"].([]string))
		// The inspector also displays tags declared in YAML frontmatter.
		switch declared := note["meta"].(map[string]any)["tags"].(type) {
		case string:
			tags = append(tags, declared)
		case []any:
			for _, value := range declared {
				if tag, ok := value.(string); ok {
					tags = append(tags, tag)
				}
			}
		}
		seen := set.New[string](0)
		for _, tag := range tags {
			tag = strings.ToLower(strings.Join(strings.Fields(strings.TrimPrefix(tag, "#")), " "))
			if tag != "" && !seen.Contains(tag) {
				pages[tag] = append(pages[tag], link)
				seen.Add(tag)
			}
		}
	}
	var content strings.Builder
	for _, tag := range slices.Sorted(maps.Keys(pages)) {
		if content.Len() > 0 {
			content.WriteByte('\n')
		}
		fmt.Fprintf(&content, "# %s\n\n", tag)
		for _, link := range pages[tag] {
			content.WriteString(link)
		}
	}
	return NoteContentResponseModel{NoteResponseModel: NoteResponseModel{Title: title}, Content: content.String()}, nil
}
