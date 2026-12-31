package fts

import (
	"strings"
	"unicode"

	snowballeng "github.com/kljensen/snowball/english"
	"github.com/rprtr258/fun/iter"
)

type Term struct {
	Term string
	Word string
	I, J int
}

// tokenize returns a slice of tokens for the given text.
func tokenize(s string) iter.Seq[Term] {
	return func(yield func(Term) bool) {
		// Find the field start and end indices.
		// Doing this in a separate pass (rather than slicing the string s
		// and collecting the result substrings right away) is significantly
		// more efficient, possibly due to cache effects.
		start := -1 // valid span start if >= 0
		for end, r := range s {
			if !unicode.IsLetter(r) && !unicode.IsNumber(r) {
				if start >= 0 {
					if !yield(Term{
						Term: s[start:end],
						I:    start,
						J:    end,
					}) {
						return
					}
					// Set start to a negative value.
					// Note: using -1 here consistently and reproducibly
					// slows down this code by a several percent on amd64.
					start = ^start
				}
			} else if start < 0 {
				start = end
			}
		}

		// Last field might end at EOF.
		if start >= 0 && !yield(Term{
			Term: s[start:],
			I:    start,
			J:    len(s),
		}) {
			return
		}
	}
}

// Analyze Analyzes the text and returns a slice of tokens.
func Analyze(text string) iter.Seq[Term] {
	return tokenize(text).
		Map(func(term Term) Term {
			term.Word = strings.ToLower(term.Term)
			term.Term = snowballeng.Stem(term.Word, false)
			return term
		})
}

// Matches retains stem matches while allowing incomplete words during typing.
func (q Term) Matches(word, stem string) bool {
	return q.Term == stem || strings.HasPrefix(word, q.Word)
}
