package infra

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/require"

	"github.com/rprtr258/flatnotes/internal"
	"github.com/rprtr258/flatnotes/internal/config"
)

func TestNoteAPI(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "image.png"), []byte("image"), 0o600))
	a, err := internal.New(dir)
	require.NoError(t, err)
	server := fiber.New()
	setupApp(server, config.Config{DataPath: dir}, a)
	for _, tc := range []struct { //nolint:paralleltest // Requests depend on notes created and updated by earlier steps.
		method, path, body string
		status             int
		contains           string
	}{
		{"POST", "/api/notes", `{"title":"A","content":"first"}`, 200, "first"},
		{"POST", "/api/notes", `{"title":"B"}`, 200, ""},
		{"PATCH", "/api/notes/A", `{"newContent":"second"}`, 200, "second"},
		{"PATCH", "/api/notes/A", `{"newTitle":"B"}`, 409, ""},
		{"PATCH", "/api/notes/A", `{"newTitle":".."}`, 400, ""},
		{"PATCH", "/api/notes/missing", `{"newContent":"oops"}`, 404, ""},
		{"GET", "/api/notes/A", "", 200, "second"},
		{"DELETE", "/api/notes/A?revision=stale", "", 412, ""},
		{"GET", "/api/notes/A", "", 200, "second"},
		{"DELETE", "/api/notes/A", "", 200, ""},
		{"DELETE", "/api/notes/A", "", 404, ""},
		{"GET", "/attachments/image.png", "", 200, "image"},
		{"POST", "/api/token", "{}", 404, ""},
		{"GET", "/api/config", "", 200, "settings"},
		{"GET", "/api/config/schema", "", 200, "additionalProperties"},
		{"POST", "/api/config/validate", `{"content":"~~~yaml config\nui: null\n~~~"}`, 200, "Expected object"},
		{"POST", "/api/notes", `{"title":"CONFIG","content":"~~~yaml config\nui: null\n~~~"}`, 422, "issues"},
		{"GET", "/api/notes/CONFIG", "", 404, ""},
		{"GET", "/api/notes/.meta/docs/CONFIG", "", 200, "lineNumbers"},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			res, err := server.Test(req)
			require.NoError(t, err)
			defer res.Body.Close()
			data, err := io.ReadAll(res.Body)
			require.NoError(t, err)
			require.Equal(t, tc.status, res.StatusCode, string(data))
			require.Contains(t, string(data), tc.contains)
		})
	}
}

func TestNoteSearchAPI(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	app, err := internal.New(dir)
	require.NoError(t, err)
	server := fiber.New()
	setupApp(server, config.Config{DataPath: dir}, app)
	request := func(method, path, body string, status int, result any) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := server.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, status, resp.StatusCode)
		if result != nil {
			require.NoError(t, json.NewDecoder(resp.Body).Decode(result))
		}
	}
	const body = `{"title":"Folder/Note","content":"orange"}`
	var created internal.NoteContentResponseModel
	request(http.MethodPost, "/api/notes", body, http.StatusOK, &created)
	require.Equal(t, "Folder/Note", created.Title)
	require.Equal(t, "orange", created.Content)
	request(http.MethodPost, "/api/notes", body, http.StatusConflict, nil)
	var hits []internal.SearchResultModel
	request(http.MethodGet, "/api/search?term=orange", "", http.StatusOK, &hits)
	require.Len(t, hits, 1)
	require.Equal(t, created.Title, hits[0].Title)
	request(http.MethodDelete, "/api/notes/Folder/Note", "", http.StatusOK, nil)
	request(http.MethodGet, "/api/notes/Folder/Note", "", http.StatusNotFound, nil)
}

func TestAssetDrop(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	server := fiber.New()
	setupApp(server, config.Config{DataPath: dir}, nil)
	var previous string
	for _, body := range []string{"\x89PNG\r\n\x1a\nfirst", "\x89PNG\r\n\x1a\nsecond", "<html>"} {
		res, err := server.Test(httptest.NewRequest("POST", "/api/assets?name=../my%20file.png", strings.NewReader(body)))
		require.NoError(t, err)
		require.Equal(t, 200, res.StatusCode)
		var asset struct {
			URL   string
			Image bool
		}
		require.NoError(t, json.NewDecoder(res.Body).Decode(&asset))
		res.Body.Close()
		require.True(t, strings.HasPrefix(asset.URL, "/attachments/assets/"))
		require.NotEqual(t, previous, asset.URL)
		previous = asset.URL
		require.Equal(t, body != "<html>", asset.Image)
		get, err := server.Test(httptest.NewRequest("GET", asset.URL, nil))
		require.NoError(t, err)
		data, err := io.ReadAll(get.Body)
		get.Body.Close()
		require.NoError(t, err)
		require.Equal(t, body, string(data))
		if asset.Image {
			require.Equal(t, "image/png", get.Header.Get("Content-Type"))
		} else {
			require.Contains(t, get.Header.Get("Content-Disposition"), "attachment")
			require.Equal(t, "application/octet-stream", get.Header.Get("Content-Type"))
		}
	}
}
