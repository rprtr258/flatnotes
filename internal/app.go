package internal

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/rprtr258/fun"
	"github.com/rprtr258/fun/set"
	"github.com/rs/zerolog/log"

	"github.com/rprtr258/wildpaper/internal/catalog"
	"github.com/rprtr258/wildpaper/internal/config"
	"github.com/rprtr258/wildpaper/internal/fts"
)

var (
	ErrTitleExists  = errors.New("the specified title already exists")
	ErrTitleInvalid = errors.New("the specified title contains invalid characters")
	ErrNotFound     = errors.New("the specified note cannot be found")
)

var (
	_reTags       = regexp.MustCompile(`(?:^|\s)#([\p{L}\p{M}\p{N}_]+)`)
	_reCodeblocks = regexp.MustCompile("`{1,3}.*?`{1,3}" /*, re.DOTALL*/)
)

// isValidTitle reports whether title is a valid (possibly nested) note
// title. The '/' separator is allowed for nesting. Backslash, control chars,
// path-traversal ("..") and empty path segments are rejected.
func isValidTitle(title string) bool {
	if isSystemTitle(title) || strings.TrimSpace(title) == "" || strings.IndexFunc(title, unicode.IsControl) >= 0 {
		return false
	}
	const _invalidChars = `<>:"\|?*` + "\n\r\t"
	if strings.ContainsAny(title, _invalidChars) {
		return false
	}
	for _, part := range strings.Split(title, "/") {
		if part == "" || part == ".." || part == "." {
			return false
		}
	}
	return true
}

func reExtract(re *regexp.Regexp, s string) (string, []string) {
	text := re.ReplaceAllLiteralString(s, " ")
	matches := re.FindAllStringSubmatch(s, -1)
	return text, fun.Map[string](func(match []string) string {
		return match[1]
	}, matches...)
}

func extractTags(content string) (string, set.Set[string]) {
	contentExCodeblock := _reCodeblocks.ReplaceAllLiteralString(content, "")
	_, tags := reExtract(_reTags, contentExCodeblock)
	contentExTags, _ := reExtract(_reTags, content)
	tagsSet := set.New[string](len(tags))
	for _, tag := range tags {
		tagsSet.Add(strings.ToLower(tag))
	}
	return contentExTags, tagsSet
}

type App struct {
	catalog catalog.Cache
	// Keep filesystem operations and the Notes/index snapshot consistent across requests.
	mu           sync.Mutex
	watch        directoryWatch
	settings     config.State
	configSource string
	reconcileAt  time.Time
	Dir          string
	Index        *fts.Index[NoteDocument]
	Notes        map[string]NoteDocument
}

func New(dir string) (*App, error) {
	if stat, err := os.Stat(dir); err != nil {
		return nil, fmt.Errorf("stat directory %q: %w", dir, err)
	} else if !stat.IsDir() {
		return nil, fmt.Errorf("not a directory: %q is not a directory", dir)
	}

	res := App{
		Dir:   dir,
		Index: fts.NewIndex[NoteDocument](),
		Notes: map[string]NoteDocument{},
	}

	res.applyConfig("")
	start := time.Now()
	log.Info().Msg("started initial indexing")
	if err := res.updateIndex(); err != nil {
		res.Close()
		return nil, fmt.Errorf("update index: %w", err)
	}
	log.Info().Dur("duration", time.Since(start)).Msg("finished initial indexing")

	return &res, nil
}

// Use the same Unicode token boundaries and stemming as the index. Only the
// markup inserted here may be rendered as HTML by the search results view.
func highlight(text string, terms []fts.Term) string {
	if len(terms) == 0 {
		return ""
	}
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		var b strings.Builder
		last := 0
		for term := range fts.Analyze(line) {
			if !slices.ContainsFunc(terms, func(q fts.Term) bool { return q.Matches(term.Word, term.Term) }) {
				continue
			}
			prefix := line[last:term.I]
			if last == 0 {
				start := len(prefix)
				for i := 0; i < 100 && start > 0; i++ {
					_, size := utf8.DecodeLastRuneInString(prefix[:start])
					start -= size
				}
				prefix = prefix[start:]
			} else if utf8.RuneCountInString(prefix) > 200 {
				break
			}
			b.WriteString(html.EscapeString(prefix))
			b.WriteString(`<b class="match term0">`)
			b.WriteString(html.EscapeString(line[term.I:term.J]))
			b.WriteString("</b>")
			last = term.J
			if b.Len() >= 300 {
				break
			}
		}
		if last == 0 {
			continue
		}
		tail := line[last:]
		count := 0
		for i := range tail {
			if count == 200 {
				tail = tail[:i]
				break
			}
			count++
		}
		b.WriteString(html.EscapeString(tail))
		lines = append(lines, b.String())
		if len(lines) == 3 {
			break
		}
	}
	return strings.Join(lines, "<br>")
}

func (app *App) DebugIndex() ([]byte, error) {
	app.mu.Lock()
	defer app.mu.Unlock()
	return json.Marshal(app.Index)
}

// Return a list of all indexed tags.
func (app *App) GetTags() ([]string, error) {
	app.mu.Lock()
	defer app.mu.Unlock()

	if err := app.updateIndex(); err != nil {
		return nil, err
	}

	res := map[string]int{}
	for _, note := range app.Notes {
		for tag := range note.Tags.All {
			res[tag]++
		}
	}

	entries := fun.Entries(res)
	slices.SortFunc(entries, func(a, b fun.Pair[string, int]) int {
		return b.V - a.V
	})
	return fun.Map[string](func(e fun.Pair[string, int]) string { return e.K }, entries...), nil
}

// taskListItemRE matches GFM task list items, e.g. "- [ ] todo" / "- [x] done".
var taskListItemRE = regexp.MustCompile(`(?m)^\s*[-*+]\s+\[([ xX])]\s+(.+)$`)

// GetTodos returns every task list item across all notes, grouped by note.
func (app *App) GetTodos() ([]NoteTodosModel, error) {
	app.mu.Lock()
	defer app.mu.Unlock()

	if err := app.updateIndex(); err != nil {
		return nil, fmt.Errorf("update index: %w", err)
	}

	res := []NoteTodosModel{}
	for _, note := range app.Notes {
		todos := []TodoItemModel{}
		for _, m := range taskListItemRE.FindAllStringSubmatch(note.Content, -1) {
			todos = append(todos, TodoItemModel{
				Text: strings.TrimSpace(m[2]),
				Done: m[1] != " ",
			})
		}
		if len(todos) == 0 {
			continue
		}

		res = append(res, NoteTodosModel{
			Title:        note.Title,
			LastModified: note.Modtime.Unix(),
			Todos:        todos,
		})
	}

	slices.SortFunc(res, func(i, j NoteTodosModel) int {
		return cmp.Compare(i.Title, j.Title)
	})

	return res, nil
}

type Sort int

const (
	SortScore Sort = iota
	SortTitle
	SortLastModified
)

func (o Sort) String() string {
	return [...]string{
		"Score",
		"Title",
		"Last Modified",
	}[o]
}

type Order string

const (
	OrderNone Order = ""
	OrderAsc  Order = "asc"
	OrderDesc Order = "desc"
)

type SearchResultModel struct {
	Score             float64  `json:"score"`
	Title             string   `json:"title"`
	LastModified      int64    `json:"lastModified"`
	TitleHighlights   *string  `json:"titleHighlights"`
	ContentHighlights *string  `json:"contentHighlights"`
	TagMatches        []string `json:"tagMatches"`
	Tags              []string `json:"tags,omitempty"`
}

// Search the index for the given term.
func (app *App) Search(
	phrase string,
	sortt Sort,
	order Order,
	limit int,
) ([]SearchResultModel, error) {
	app.mu.Lock()
	defer app.mu.Unlock()

	if err := app.updateIndex(); err != nil {
		return nil, fmt.Errorf("update index: %w", err)
	}

	phrase = strings.TrimSpace(phrase)

	var hits []fts.Hit
	// Parse Query
	if phrase == "*" {
		hits = fun.MapToSlice(app.Notes, func(_ string, doc NoteDocument) fts.Hit {
			return fts.Hit{
				ID:    doc.ID(),
				Tags:  nil,
				Score: 0,
				Terms: nil,
			}
		})
	} else {
		query, tags := extractTags(phrase)
		hits = app.Index.Search(query, tags.List())
	}

	slices.SortFunc(hits, func(i, j fts.Hit) int {
		var result int
		switch sortt {
		case SortTitle:
			result = cmp.Compare(i.ID, j.ID)
		case SortLastModified:
			result = app.Notes[i.ID].Modtime.Compare(app.Notes[j.ID].Modtime)
		default:
			result = cmp.Compare(i.Score, j.Score)
		}
		if order != OrderAsc {
			result = -result
		}
		if result != 0 {
			return result
		}
		if byTime := app.Notes[j.ID].Modtime.Compare(app.Notes[i.ID].Modtime); byTime != 0 {
			return byTime
		}
		return cmp.Compare(i.ID, j.ID)
	})

	if limit > 0 {
		hits = fun.Subslice(0, limit, hits...)
	}

	return fun.Map[SearchResultModel](func(hit fts.Hit) SearchResultModel {
		doc := app.Notes[hit.ID]
		toOption := func(s string) *string {
			return fun.IF(s == "", nil, &s)
		}
		return SearchResultModel{
			Score:             hit.Score,
			Title:             doc.Title,
			LastModified:      doc.Modtime.Unix(),
			TitleHighlights:   toOption(highlight(doc.Title, hit.Terms)),
			ContentHighlights: toOption(highlight(doc.Content, hit.Terms)),
			TagMatches:        hit.Tags,
			Tags:              slices.Sorted(doc.Tags.All),
		}
	}, hits...), nil
}

func (app *App) GetNote(title string) (NoteContentResponseModel, error) {
	if isSystemTitle(title) {
		return app.systemNote(title)
	}
	app.mu.Lock()
	defer app.mu.Unlock()

	note, err := app.getNote(title)
	if err != nil {
		return NoteContentResponseModel{}, err
	}

	modtime, err := note.LastModified()
	if err != nil {
		return NoteContentResponseModel{}, fmt.Errorf("get last modified time %q: %w", title, err)
	}

	content, err := note.GetContent()
	if err != nil {
		return NoteContentResponseModel{}, fmt.Errorf("get content: %w", err)
	}

	return NoteContentResponseModel{
		NoteResponseModel: NoteResponseModel{
			Title:        note.Title,
			LastModified: modtime.Unix(),
		},
		Content:  content,
		Revision: contentRevision(content),
	}, nil
}

func (app *App) CreateNote(title, content string) (NoteContentResponseModel, error) {
	app.mu.Lock()
	defer app.mu.Unlock()

	if !isValidTitle(title) {
		return NoteContentResponseModel{}, ErrTitleInvalid
	}

	if err := validateConfig(title, content); err != nil {
		return NoteContentResponseModel{}, err
	}
	note := Note{Title: title, NotesDir: app.Dir}
	lastModified, err := note.save(nil, &content)
	if err != nil {
		return NoteContentResponseModel{}, err
	}

	app.replace(document(title, content, lastModified))
	return NoteContentResponseModel{
		NoteResponseModel: NoteResponseModel{
			Title:        note.Title,
			LastModified: lastModified.Unix(),
		},
		Content:  content,
		Revision: contentRevision(content),
	}, nil
}

func (app *App) UpdateNote(title string, data NotePatchModel) (NoteContentResponseModel, error) {
	app.mu.Lock()
	defer app.mu.Unlock()

	return app.updateNote(title, data)
}

func (app *App) updateNote(title string, data NotePatchModel) (NoteContentResponseModel, error) {
	previous, err := app.getNote(title)
	if err != nil {
		return NoteContentResponseModel{}, err
	}
	note := previous
	if data.NewTitle != nil {
		note.Title = strings.TrimSpace(*data.NewTitle)
		if !isValidTitle(note.Title) {
			return NoteContentResponseModel{}, ErrTitleInvalid
		}
	}
	if note.Title == "CONFIG" {
		if data.NewContent == nil {
			content, err := previous.GetContent()
			if err != nil {
				return NoteContentResponseModel{}, err
			}
			data.NewContent = &content
		}
		if err := validateConfig(note.Title, *data.NewContent); err != nil {
			return NoteContentResponseModel{}, err
		}
	}
	modified, err := note.save(&previous, data.NewContent)
	if err != nil {
		return NoteContentResponseModel{}, err
	}
	if title == "CONFIG" && note.Title != "CONFIG" {
		app.applyConfig("")
	}
	app.invalidate(title)
	var content string
	if data.NewContent != nil {
		content = *data.NewContent
	} else {
		content, err = note.GetContent()
		if err != nil {
			app.reconcileAt = time.Time{}
			return NoteContentResponseModel{}, err
		}
	}
	doc := document(note.Title, content, modified)
	app.replace(doc)
	return NoteContentResponseModel{
		NoteResponseModel: NoteResponseModel{
			Title:        note.Title,
			LastModified: doc.Modtime.Unix(),
		},
		Content:  doc.Content,
		Revision: contentRevision(doc.Content),
	}, nil
}

func (app *App) DeleteNote(title string) error {
	return app.DeleteNoteIfCurrent(title, "")
}

var ErrNoteChanged = errors.New("note changed on disk")

func (app *App) DeleteNoteIfCurrent(title, revision string) error {
	app.mu.Lock()
	defer app.mu.Unlock()

	note, err := app.getNote(title)
	if err != nil {
		return err
	}

	if revision != "" {
		content, err := note.GetContent()
		if err != nil {
			return err
		}
		if contentRevision(content) != revision {
			return ErrNoteChanged
		}
	}
	if err := note.Delete(); err != nil {
		return err
	}
	if title == "CONFIG" {
		app.applyConfig("")
	}
	app.invalidate(title)
	return nil
}

func (app *App) invalidate(title string) {
	if _, ok := app.Notes[title]; ok {
		app.Index.Delete(title)
		delete(app.Notes, title)
	}
}
