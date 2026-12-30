package infra

import (
	"io"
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
		{"DELETE", "/api/notes/A", "", 200, ""},
		{"DELETE", "/api/notes/A", "", 404, ""},
		{"GET", "/attachments/image.png", "", 200, "image"},
		{"POST", "/api/token", "{}", 404, ""},
		{"GET", "/api/config", "", 404, ""},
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
