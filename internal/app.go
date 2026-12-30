package internal

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/rprtr258/fun"
	"github.com/rprtr258/fun/set"
	"github.com/rs/zerolog/log"

	"github.com/rprtr258/flatnotes/internal/fts"
)

var (
	ErrTitleExists  = errors.New("the specified title already exists")
	ErrTitleInvalid = errors.New("the specified title contains invalid characters")
	ErrNotFound     = errors.New("the specified note cannot be found")
)

var (
	_reTags       = regexp.MustCompile(`(?:^|\s)#([\p{L}\p{M}\p{N}_]+)`) // TODO: get from metadata
	_reCodeblocks = regexp.MustCompile("`{1,3}.*?`{1,3}" /*, re.DOTALL*/)
)

// isValidTitle reports whether title is a valid (possibly nested) note
// title. The '/' separator is allowed for nesting. Backslash, control chars,
// path-traversal ("..") and empty path segments are rejected.
func isValidTitle(title string) bool {
	if strings.TrimSpace(title) == "" || strings.IndexFunc(title, unicode.IsControl) >= 0 {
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

// Similar to re.sub but returns a tuple of:
//
// - `string` with matches removed
// - list of matches
func reExtract(re *regexp.Regexp, s string) (string, []string) {
	text := re.ReplaceAllLiteralString(s, " ")
	matches := re.FindAllStringSubmatch(s, -1)
	return text, fun.Map[string](func(match []string) string {
		return match[1]
	}, matches...)
}

// Strip tags from the given content and return a tuple consisting of:
//
// - The content without the tags.
// - A set of tags converted to lowercase.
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
	// Keep filesystem operations and the Notes/index snapshot consistent across requests.
	mu    sync.Mutex
	Dir   string
	Index *fts.Index[NoteDocument]
	// all Notes
	Notes map[string]NoteDocument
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

	// for now loaded from fs on startup
	start := time.Now()
	log.Info().Msg("started initial indexing")
	if err := res.updateIndex(); err != nil {
		return nil, fmt.Errorf("update index: %w", err)
	}
	log.Info().Dur("duration", time.Since(start)).Msg("finished initial indexing")

	return &res, nil
}

type SearchResult struct {
	Note
	Score                              float64
	TitleHighlights, ContentHighlights string
	TagMatches                         []string
}

func (app *App) newSearchResult(hit fts.Hit) (SearchResult, error) {
	note, err := app.getNote(hit.ID)
	if err != nil {
		return SearchResult{}, fmt.Errorf("get note %q: %w", hit.ID, err)
	}

	return SearchResult{
		Note:              note,
		Score:             hit.Score,
		TitleHighlights:   highlight(note.Title, hit.Terms),
		ContentHighlights: highlight(app.Notes[hit.ID].Content, hit.Terms),
		TagMatches:        hit.Tags,
	}, nil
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
			if !slices.ContainsFunc(terms, func(q fts.Term) bool { return q.Term == term.Term }) {
				continue
			}
			prefix := []rune(line[last:term.I])
			if last == 0 && len(prefix) > 100 {
				prefix = prefix[len(prefix)-100:]
			}
			if last != 0 && len(prefix) > 200 {
				break
			}
			b.WriteString(html.EscapeString(string(prefix)))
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
		tail := []rune(line[last:])
		b.WriteString(html.EscapeString(string(tail[:min(len(tail), 200)])))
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

func (app *App) getNote(title string) (Note, error) {
	if !isValidTitle(title) {
		return Note{}, ErrTitleInvalid
	}
	note := Note{Title: title, NotesDir: app.Dir}
	if _, err := note.LastModified(); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Note{}, ErrNotFound
		}
		return Note{}, err
	}
	return note, nil
}

// Return a list containing a Note object for every markdown file in the
// notes directory, including those in nested subdirectories.
func (app *App) getNotes() ([]Note, error) {
	res := []Note{}
	err := filepath.WalkDir(app.Dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if !strings.HasSuffix(path, _markdownExt) {
			return nil
		}
		rel, err := filepath.Rel(app.Dir, path)
		if err != nil {
			return fmt.Errorf("rel path %q: %w", path, err)
		}
		title := filepath.ToSlash(strings.TrimSuffix(rel, _markdownExt))
		if !isValidTitle(title) {
			return nil
		}
		note, err := app.getNote(title)
		if err != nil {
			return fmt.Errorf("new note %q: %w", title, err)
		}
		res = append(res, note)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk: %w", err)
	}
	return res, nil
}

// Synchronize the index with the notes directory.
// TODO: optimize
func (app *App) updateIndex() error {
	indexed := set.New[string](0)
	docs := []NoteDocument{}
	for id, doc := range app.Notes {
		idxFilename := id + _markdownExt
		idxFilepath := filepath.Join(app.Dir, idxFilename)
		if _, err := os.Stat(idxFilepath); os.IsNotExist(err) {
			// Delete missing
			app.Index.Delete(id)
			delete(app.Notes, id)
			log.Info().Str("id", id).Msg("removed from index")
		} else if stat, err := os.Stat(idxFilepath); err == nil && !stat.ModTime().Equal(doc.Modtime) {
			note, err := app.getNote(id)
			if err != nil {
				return fmt.Errorf("get note %q: %w", id, err)
			}

			doc, err := toDocument(note)
			if err != nil {
				return fmt.Errorf("get document, %q: %w", note.Title, err)
			}

			docs = append(docs, doc)

			// Update modified
			log.Info().Str("id", id).Msg("updated")

			indexed.Add(id)
		} else {
			// Ignore already indexed
			indexed.Add(id)
		}
	}

	// Add new
	notes, err := app.getNotes()
	if err != nil {
		return fmt.Errorf("get notes: %w", err)
	}

	for _, note := range notes {
		if indexed.Contains(note.Title) {
			continue
		}

		doc, err := toDocument(note)
		if err != nil {
			return fmt.Errorf("get document, %q: %w", note.Title, err)
		}

		docs = append(docs, doc)
		log.Info().Str("title", note.Title).Msg("added to index")
	}

	for _, doc := range docs {
		if _, exists := app.Notes[doc.ID()]; exists {
			app.Index.Delete(doc.ID())
		}
	}
	app.Index.Add(docs...)
	for _, doc := range docs {
		app.Notes[doc.ID()] = doc
	}

	return nil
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

	return fun.MapErr[SearchResultModel](func(hit fts.Hit) (SearchResultModel, error) {
		searchRes, err := app.newSearchResult(hit)
		if err != nil {
			return SearchResultModel{}, fmt.Errorf("map search result %v: %w", hit, err)
		}

		modtime, err := searchRes.LastModified()
		if err != nil {
			return SearchResultModel{}, fmt.Errorf("get last modified time %q: %w", searchRes.Title, err)
		}

		toOption := func(s string) *string {
			return fun.IF(s == "", nil, &s)
		}
		return SearchResultModel{
			Score:             searchRes.Score,
			Title:             searchRes.Title,
			LastModified:      modtime.Unix(),
			TitleHighlights:   toOption(searchRes.TitleHighlights),
			ContentHighlights: toOption(searchRes.ContentHighlights),
			TagMatches:        searchRes.TagMatches,
		}, nil
	}, hits...)
}

func (app *App) GetNote(title string) (NoteContentResponseModel, error) {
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
		Content: content,
	}, nil
}

func (app *App) CreateNote(title, content string) (NoteContentResponseModel, error) {
	app.mu.Lock()
	defer app.mu.Unlock()

	if !isValidTitle(title) {
		return NoteContentResponseModel{}, ErrTitleInvalid
	}

	note := Note{Title: title, NotesDir: app.Dir}
	lastModified, err := note.save(nil, &content)
	if err != nil {
		return NoteContentResponseModel{}, err
	}

	return NoteContentResponseModel{
		NoteResponseModel: NoteResponseModel{
			Title:        note.Title,
			LastModified: lastModified.Unix(),
		},
		Content: content,
	}, nil
}

func (app *App) UpdateNote(title string, data NotePatchModel) (NoteContentResponseModel, error) {
	app.mu.Lock()
	defer app.mu.Unlock()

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
	if _, err := note.save(&previous, data.NewContent); err != nil {
		return NoteContentResponseModel{}, err
	}
	// A replacement may have the same timestamp on coarse-grained filesystems.
	app.invalidate(title)
	if note.Title != title {
		app.invalidate(note.Title)
	}

	doc, err := toDocument(note)
	if err != nil {
		return NoteContentResponseModel{}, fmt.Errorf("get note data %q: %w", title, err)
	}

	return NoteContentResponseModel{
		NoteResponseModel: NoteResponseModel{
			Title:        note.Title,
			LastModified: doc.Modtime.Unix(),
		},
		Content: doc.Content,
	}, nil
}

func (app *App) DeleteNote(title string) error {
	app.mu.Lock()
	defer app.mu.Unlock()

	note, err := app.getNote(title)
	if err != nil {
		return err
	}

	if err := note.Delete(); err != nil {
		return err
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
