package infra

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/require"

	"github.com/rprtr258/wildpaper/internal"
	"github.com/rprtr258/wildpaper/internal/config"
	"github.com/rprtr258/wildpaper/internal/query"
)

func TestProgramAPI(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(content string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "Work.md"), []byte(content), 0o600))
	}
	write("~~~query\nfrom tasks where xyz\n~~~")
	a, err := internal.New(dir)
	require.NoError(t, err)
	defer a.Close()
	server := fiber.New()
	setupApp(server, config.Config{DataPath: dir}, a)
	request := func(path, body string, status int) string {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		req := httptest.NewRequest(method, "/api/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res, err := server.Test(req)
		require.NoError(t, err)
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		require.Equal(t, status, res.StatusCode, string(data))
		return string(data)
	}
	require.Contains(t, request("notes/.meta%2Fdocs%2FQUERY", "", 200), "from notes")
	require.Contains(t, request("notes/.meta/DOCTOR", "", 200), "invalid-query")
	require.Contains(t, request("doctor", "", 200), "invalid-query")
	request("doctor/external", "{}", 403)
	tasks := "- [ ] Same\n- [ ] Same\n"
	write(tasks)
	require.NotContains(t, request("doctor", "", 200), "invalid-query")
	request("query", `{"text":"from tasks where xyz"}`, 422)
	require.Contains(t, request("query", `{"blocks":["from tasks","from missing"]}`, 200), "message")
	var result query.Result
	require.NoError(t, json.Unmarshal([]byte(request("query", `{"text":"from tasks"}`, 200)), &result))
	revision := result.Groups[0].Rows[1]["_revision"].(string)
	require.Contains(t, request("notes/Work", "", 200), revision)
	body := `{"revision":"` + revision + `","note":"Work","line":2,"done":true}`
	request("tasks/set", body, 204)
	content, err := os.ReadFile(filepath.Join(dir, "Work.md"))
	require.NoError(t, err)
	require.Equal(t, "- [ ] Same\n- [x] Same\n", string(content))
	write("external edit\n" + tasks)
	request("tasks/set", body, 409)
}
