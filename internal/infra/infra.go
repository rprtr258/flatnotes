package infra

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/gofiber/contrib/fiberzerolog"
	"github.com/gofiber/fiber/v2"
	"github.com/rprtr258/fun"
	"github.com/rs/zerolog/log"

	"github.com/rprtr258/flatnotes/internal"
	"github.com/rprtr258/flatnotes/internal/config"
)

var (
	responseTitleExists = func(c *fiber.Ctx) error {
		return c.Status(fiber.StatusConflict).JSON(map[string]string{
			"message": "Note with specified title already exists.",
		})
	}
	responseTitleInvalid = func(c *fiber.Ctx) error {
		return c.Status(fiber.StatusBadRequest).JSON(map[string]string{
			"message": "Title contains invalid characters.",
		})
	}
	responseNoteNotFound = func(c *fiber.Ctx) error {
		return c.Status(fiber.StatusNotFound).JSON(map[string]string{
			"message": "The note cannot be found.",
		})
	}
)

func noteError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, internal.ErrTitleInvalid):
		return responseTitleInvalid(c)
	case errors.Is(err, internal.ErrTitleExists):
		return responseTitleExists(c)
	case errors.Is(err, internal.ErrNotFound):
		return responseNoteNotFound(c)
	default:
		return err
	}
}

func setupApp(fapp *fiber.App, cfg config.Config, app *internal.App) {
	root := func(c *fiber.Ctx) error {
		html, err := os.ReadFile("flatnotes/dist/index.html")
		if err != nil {
			return fmt.Errorf("read index.html: %w", err)
		}

		c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
		return c.Send(html)
	}
	fapp.Get("/", root)

	fapp.Get("/search", root)
	fapp.Get("/new", root)
	fapp.Get("/note/*", root)
	fapp.Get("/todos", root)

	// noteTitle extracts the (possibly nested) note title from a wildcard route
	// param and unescapes it.
	noteTitle := func(c *fiber.Ctx) (string, error) {
		return url.PathUnescape(strings.TrimPrefix(c.Params("*"), "/"))
	}

	// Get a specific note.
	fapp.Get("/api/notes/*", func(c *fiber.Ctx) error {
		title, err := noteTitle(c)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Errorf("invalid title: %w", err).Error())
		}

		res, err := app.GetNote(title)
		if err != nil {
			return noteError(c, err)
		}
		return c.JSON(res)
	})

	// Create a new note.
	fapp.Post("/api/notes", func(c *fiber.Ctx) error {
		var data struct {
			Title   string `json:"title"`
			Content string `json:"content"`
		}
		if err := c.BodyParser(&data); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, err.Error())
		}
		data.Title = strings.TrimSpace(data.Title)

		res, err := app.CreateNote(data.Title, data.Content)
		if err != nil {
			return noteError(c, err)
		}
		return c.JSON(res)
	})

	fapp.Patch("/api/notes/*", func(c *fiber.Ctx) error {
		title, err := noteTitle(c)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Errorf("invalid title: %w", err).Error())
		}

		var newData internal.NotePatchModel
		if err := c.BodyParser(&newData); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, err.Error())
		}

		res, err := app.UpdateNote(title, newData)
		if err != nil {
			return noteError(c, err)
		}
		return c.JSON(res)
	})

	fapp.Delete("/api/notes/*", func(c *fiber.Ctx) error {
		title, err := noteTitle(c)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Errorf("invalid title: %w", err).Error())
		}

		if err := app.DeleteNote(title); err != nil {
			return noteError(c, err)
		}

		return nil
	})

	// Get a list of all indexed tags.
	fapp.Get("/api/tags", func(c *fiber.Ctx) error {
		tags, err := app.GetTags()
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, fmt.Errorf("get tags: %w", err).Error())
		}

		return c.JSON(tags)
	})

	// Get all task list items grouped by note.
	fapp.Get("/api/todos", func(c *fiber.Ctx) error {
		res, err := app.GetTodos()
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, fmt.Errorf("get todos: %w", err).Error())
		}

		return c.JSON(res)
	})

	// Perform a full text search on all notes.
	fapp.Get("/api/search", func(c *fiber.Ctx) error {
		term := c.Query("term")
		sort := fun.
			Switch(c.Query("sort"), internal.SortScore).
			Case(internal.SortScore, "score").
			Case(internal.SortTitle, "title").
			Case(internal.SortLastModified, "lastModified").
			End()
		order := fun.
			Switch(c.Query("order"), internal.OrderDesc).
			Case(internal.OrderDesc, "desc").
			Case(internal.OrderAsc, "asc").
			End()
		limit := c.QueryInt("limit", 0)

		res, err := app.Search(term, sort, order, limit)
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, fmt.Errorf("search: %w", err).Error())
		}

		return c.JSON(res)
	})

	if os.Getenv("DEBUG") != "" {
		fapp.Get("/api/debug/index", func(c *fiber.Ctx) error {
			data, err := app.DebugIndex()
			if err != nil {
				return err
			}
			return c.Type("json").Send(data)
		})
	}

	fapp.Static("/", "./flatnotes/dist")
	fapp.Static("/static", filepath.Join(cfg.DataPath, "static"))

	fapp.Get("/attachments/*", func(c *fiber.Ctx) error {
		rel, err := url.PathUnescape(c.Params("*"))
		if err != nil || !filepath.IsLocal(rel) {
			return fiber.ErrBadRequest
		}
		file, err := os.OpenInRoot(cfg.DataPath, filepath.FromSlash(rel))
		if err != nil {
			return fiber.ErrNotFound
		}
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			file.Close()
			return fiber.ErrNotFound
		}
		c.Type(strings.TrimPrefix(filepath.Ext(rel), "."))
		return c.SendStream(file, int(info.Size()))
	})
}

func Run(ctx context.Context, cfg config.Config) error {
	app := fiber.New(fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			if e, ok := err.(*fiber.Error); ok {
				if e.Code == fiber.StatusNotFound && !strings.HasPrefix(c.Path(), "/api/") && !strings.HasPrefix(c.Path(), "/attachments/") {
					return c.Redirect("/")
				}

				return c.Status(e.Code).SendString(e.Message)
			}

			return c.Status(fiber.StatusInternalServerError).SendString(err.Error())
		},
	})
	app.Use(fiberzerolog.New(fiberzerolog.Config{
		Logger: &log.Logger,
	}))
	// app.Use(swagger.New(swagger.Config{
	// 	BasePath: "/",
	// 	FilePath: "./swagger.json", // FUCK YOU I DONT WANT TO WRITE COMMENTS AND GENERATE SHIT
	// 	Path:     "docs",
	// 	Title:    "Fiber API documentation",
	// }))

	appLogic, err := internal.New(cfg.DataPath)
	if err != nil {
		return fmt.Errorf("NewFlatnotes: %w", err)
	}
	// defer flatnotes.index.Close()

	setupApp(app, cfg, appLogic)

	go func() {
		<-ctx.Done()
		if err := app.ShutdownWithContext(ctx); err != nil {
			log.Err(err).Msg("shutdown")
		}
	}()

	return app.Listen(":8080")
}
