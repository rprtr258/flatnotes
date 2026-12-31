package catalog

import (
	"context"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func write(t *testing.T, dir, path, content string) {
	t.Helper()
	full := filepath.Join(dir, path)
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o700))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
}

func TestCatalog(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, "nested/My note.md", "---\ntitle: custom\ntags: [metadata]\n---\n#work #Work\n- [ ] first #Task\n- [X] second\n\n[one](../Other.md#привет-мир) ![photo](../assets/a%20b.png)\n[[/Other]]\n\n```query\nfrom tasks\n```\n\n````markdown\n- [ ] #sample [[missing]]\n```query\nfrom invalid\n```\n````\n\n[ref][photo]\n\n[photo]: ../assets/a%20b.png")
	write(t, dir, "assets/a b.png", "file")
	write(t, dir, "Other.md", "# Привет мир")
	var c Cache
	s, err := c.Scan(dir)
	require.NoError(t, err)
	require.Len(t, s.Tables["notes"], 2)
	n := s.Tables["notes"][1]
	require.Equal(t, "nested/My note", n["title"])
	require.Equal(t, "custom", n["meta"].(map[string]any)["title"])
	require.Equal(t, []string{"task", "work"}, n["tags"])
	require.Len(t, s.Tables["tasks"], 2)
	require.Equal(t, 6, s.Tables["tasks"][0]["line"])
	require.Equal(t, []string{"task"}, s.Tables["tasks"][0]["tags"])
	require.Equal(t, true, s.Tables["tasks"][1]["done"])
	require.Len(t, s.Tables["links"], 4)
	require.Equal(t, 2, s.Tables["files"][0]["references"])
	require.Equal(t, []Block{{"nested/My note", 13, "from tasks\n"}}, s.Queries)
	require.Empty(t, s.Tables["diagnostics"])
	require.NoError(t, os.Remove(filepath.Join(dir, "Other.md")))
	write(t, dir, "assets/unused.png", "new")
	s, err = c.Scan(dir)
	require.NoError(t, err)
	require.Contains(t, s.Doctor(), "broken-note (2)")
	require.Contains(t, s.Doctor(), "/note/nested/My%20note?line=9")
	require.Contains(t, s.Doctor(), "unused-file")
	write(t, dir, "Other.md", "# Changed")
	s, err = c.Scan(dir)
	require.NoError(t, err)
	require.NotContains(t, s.Doctor(), "broken-note")
	require.Contains(t, s.Doctor(), "broken-anchor")
	fresh, err := Scan(dir)
	require.NoError(t, err)
	require.Equal(t, fresh.Tables, s.Tables)
}

func TestHiddenEntries(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, ".git/config", "private")
	write(t, dir, "work/.pi/log.md", "#hidden")
	write(t, dir, "work/.draft.md", "#hidden")
	write(t, dir, "assets/.secret", "private")
	s, err := Scan(dir)
	require.NoError(t, err)
	require.Empty(t, s.Tables["notes"])
	require.Empty(t, s.Tables["files"])
	require.Empty(t, s.Tables["diagnostics"])
}

func TestLint(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, ".meta/DOCTOR.md", "[[hidden]]")
	write(t, dir, "Lint.md", "---\ninvalid: [\n---\n[bad](open\n\n`[ok](ignore`\n\n[sys](.meta/docs/index.md)\n\n```md\n[skip](missing.md)\n")
	s, err := Scan(dir)
	require.NoError(t, err)
	require.Len(t, s.Tables["notes"], 1)
	require.Len(t, s.Tables["links"], 1)
	require.Equal(t, false, s.Tables["links"][0]["broken"])
	for _, rule := range []string{"markdown-link (1)", "invalid-frontmatter", "reserved-path", "markdown-fence"} {
		require.Contains(t, s.Doctor(), rule)
	}
}

func TestToggle(t *testing.T) {
	t.Parallel()
	src := "---\r\nfoo: bar\r\n---\r\n- [ ] same\r\n- [ ] same\r\n\r\n```\r\n- [ ] same\r\n```"
	result, err := Toggle(src, 5, true)
	require.NoError(t, err)
	require.Equal(t, "---\r\nfoo: bar\r\n---\r\n- [ ] same\r\n- [x] same\r\n\r\n```\r\n- [ ] same\r\n```", result)
	_, err = Toggle(src, 8, true)
	require.Error(t, err)
}

func TestExternal(t *testing.T) {
	t.Parallel()
	for _, addr := range []string{"127.0.0.1", "::1", "::ffff:10.0.0.2", "100.64.5.6", "169.254.169.254", "fc00::1", "2002::1", "192.0.2.1"} {
		require.False(t, public(netip.MustParseAddr(addr)))
	}
	require.True(t, public(netip.MustParseAddr("1.1.1.1")))
	_, err := dialPublic(context.Background(), "tcp", "127.0.0.1:80")
	require.ErrorIs(t, err, errBlocked)
}

func TestBracketAnchors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, "nested/index.md", "# Getting Started\n\n[[#Getting Started]] [[/My Guide#100% ready]] [plain] [[#Missing]] `[[#ignored]]`")
	write(t, dir, "My Guide.md", "# 100% ready")
	s, err := Scan(dir)
	require.NoError(t, err)
	links := s.Tables["links"]
	require.Len(t, links, 3)
	require.Equal(t, "nested/index", links[0]["target"])
	require.Equal(t, "Getting Started", links[0]["fragment"])
	require.Equal(t, false, links[0]["broken"])
	require.Equal(t, "My Guide", links[1]["target"])
	require.Equal(t, false, links[1]["broken"])
	require.Equal(t, true, links[2]["broken"])
	require.Contains(t, s.Doctor(), "broken-anchor")
}

func TestLinkPaths(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, "nested/index.md", "[[/root/link]] [a](/root/link)\n[[dir/link#Intro]] [b](dir/link#Intro)\n[[https://example.org/path?q=1#top]] [c](https://example.org/path?q=1#top)\n[[www.example.org]] [d](www.example.org)")
	write(t, dir, "root/link.md", "# Root")
	write(t, dir, "nested/dir/link.md", "# Intro")
	s, err := Scan(dir)
	require.NoError(t, err)
	links := s.Tables["links"]
	require.Len(t, links, 8, "%v", links)
	for i, target := range []string{"root/link", "nested/dir/link", "https://example.org/path?q=1", "https://www.example.org"} {
		for _, link := range links[2*i : 2*i+2] {
			require.Equal(t, target, link["target"])
			require.NotEqual(t, true, link["broken"])
		}
	}
}

func TestFootnotes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, "Note.md", "Text.[^1] More.[^2]\n\n[^1]: Short\n\n[^2]: A #source tag.")
	var c Cache
	s, err := c.Scan(dir)
	require.NoError(t, err)
	require.Empty(t, s.Tables["links"])
	require.Empty(t, s.Tables["diagnostics"])
	require.Equal(t, []string{"source"}, s.Tables["notes"][0]["tags"])
}

func TestFootnoteDiagnostics(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, "Note.md", "é [^missing] [^a] [^a] `[^code]` \\[^escaped]\n\n[^a]: first\n[^a]: second\n\n```\n[^a]: example\n```")
	var c Cache
	s, err := c.Scan(dir)
	require.NoError(t, err)
	diagnostics := s.Tables["diagnostics"]
	require.Len(t, diagnostics, 2)
	for _, d := range diagnostics {
		switch d["rule"] {
		case "duplicate-footnote":
			require.Equal(t, 4, d["line"])
			require.Equal(t, "a", d["target"])
		case "missing-footnote":
			require.Equal(t, 1, d["line"])
			require.Equal(t, 3, d["column"])
			require.Equal(t, "missing", d["target"])
		default:
			t.Fatalf("unexpected diagnostic: %v", d)
		}
	}
}
