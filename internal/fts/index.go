package fts

import (
	"sync"

	"github.com/rprtr258/fun"
)

type DocumentField struct {
	Content string
	Terms   []string
	Weight  float64
}

type Document interface {
	ID() string
	Fields() map[string]DocumentField
}

// Index is an inverted Index. It maps tokens to document IDs.
type Index[D Document] struct {
	mu    sync.RWMutex
	stems map[posting]string
	byDoc map[string][]posting
	// Field -> Term -> Document ID -> Term count in document field
	InvIndex map[string]map[string]map[string]int
	// Field -> Term -> Term frequency among all documents field
	TermFreq map[string]map[string]int
}

type posting struct{ field, term string }

func NewIndex[D Document]() *Index[D] {
	InvIndex := map[string]map[string]map[string]int{}
	TermFreq := map[string]map[string]int{}
	for field := range fun.Zero[D]().Fields() {
		if _, ok := InvIndex[field]; !ok {
			InvIndex[field] = map[string]map[string]int{}
		}

		if _, ok := TermFreq[field]; !ok {
			TermFreq[field] = map[string]int{}
		}
	}

	return &Index[D]{
		mu:       sync.RWMutex{},
		InvIndex: InvIndex,
		stems:    make(map[posting]string),
		byDoc:    make(map[string][]posting),
		TermFreq: TermFreq,
	}
}

func (idx *Index[D]) add(field, term, docID string, cnt int) {
	if _, ok := idx.InvIndex[field][term]; !ok {
		idx.InvIndex[field][term] = map[string]int{}
	}

	if idx.InvIndex[field][term][docID] == 0 {
		idx.byDoc[docID] = append(idx.byDoc[docID], posting{field, term})
	}
	idx.InvIndex[field][term][docID] += cnt
	idx.TermFreq[field][term] += cnt
}

// add adds documents to the index.
func (idx *Index[D]) Add(docs ...D) {
	idx.mu.Lock()
	defer idx.mu.Unlock()

	for _, doc := range docs {
		for fieldName, field := range doc.Fields() {
			Analyze(field.Content)(func(term Term) bool {
				idx.add(fieldName, term.Word, doc.ID(), 1)
				idx.stems[posting{fieldName, term.Word}] = term.Term
				return true
			})
			for _, term := range field.Terms {
				idx.add(fieldName, term, doc.ID(), 1)
			}
		}
	}
}

func (idx *Index[D]) Delete(id string) {
	idx.mu.Lock()
	defer idx.mu.Unlock()

	for _, p := range idx.byDoc[id] {
		docs := idx.InvIndex[p.field][p.term]
		idx.TermFreq[p.field][p.term] -= docs[id]
		delete(docs, id)
		if len(docs) == 0 {
			delete(idx.stems, p)
			delete(idx.InvIndex[p.field], p.term)
			delete(idx.TermFreq[p.field], p.term)
		}
	}
	delete(idx.byDoc, id)
}

type Hit struct {
	ID    string
	Score float64
	Terms []Term
	Tags  []string
}

// search queries the index for the given text.
func (idx *Index[D]) Search(query string, tags []string) []Hit {
	idx.mu.RLock()
	defer idx.mu.RUnlock()

	scores := map[string]float64{}

	queryTokens := Analyze(query).Slice()
	for fieldName, field := range fun.Zero[D]().Fields() {
		if len(queryTokens) == 0 {
			break
		}
		for word, docs := range idx.InvIndex[fieldName] {
			stem := idx.stems[posting{fieldName, word}]
			weight := 0.0
			for _, token := range queryTokens {
				if token.Matches(word, stem) {
					weight += field.Weight
				}
			}
			if weight == 0 {
				continue
			}
			for docID, cnt := range docs {
				scores[docID] += float64(cnt) / float64(idx.TermFreq[fieldName][word]) * weight
			}
		}
	}

	// Explicit tags are exact, conjunctive filters. A tag-only query
	// starts from the first tag instead of requiring a free-text hit.
	for i, tag := range tags {
		matches := idx.InvIndex["Tags"][tag]
		if i == 0 && len(queryTokens) == 0 {
			for id := range matches {
				scores[id] = 1
			}
		}
		for id := range scores {
			if matches[id] == 0 {
				delete(scores, id)
			}
		}
	}
	return fun.MapToSlice(scores, func(id string, score float64) Hit {
		return Hit{
			ID:    id,
			Score: score,
			Terms: queryTokens,
			Tags:  tags,
		}
	})
}
