package internal

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkNotes(b *testing.B) {
	for _, n := range []int{1000, 10000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			dir := b.TempDir()
			for i := range n {
				body := fmt.Sprintf("project%d #work\n- [ ] task %d", i, i)
				if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("note%d.md", i)), []byte(body), 0o600); err != nil {
					b.Fatal(err)
				}
			}
			a, err := New(dir)
			if err != nil {
				b.Fatal(err)
			}
			defer a.Close()
			bench := func(name string, run func() error) {
				b.Run(name, func(b *testing.B) {
					b.ReportAllocs()
					for b.Loop() {
						if err := run(); err != nil {
							b.Fatal(err)
						}
					}
				})
			}
			search := func() error { _, err := a.Search("task", SortScore, OrderDesc, 20); return err }
			bench("Search", search)
			bench("Tags", func() error { _, err := a.GetTags(); return err })
			bench("Todos", func() error { _, err := a.GetTodos(); return err })
			i := 0
			bench("EditAndSearch", func() error {
				i++
				if _, err := a.UpdateNote("note0", NotePatchModel{NewContent: new(fmt.Sprintf("task revision%d", i))}); err != nil {
					return err
				}
				_, err := a.Search("revision", SortScore, OrderDesc, 20)
				return err
			})
		})
	}
}
