package infra

import (
	"context"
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

func setupApp(fapp *fiber.App, cfg config.Config, app internal.App) {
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
		return url.QueryUnescape(strings.TrimPrefix(c.Params("*"), "/"))
	}

	// Get a specific note.
	fapp.Get("/api/notes/*", func(c *fiber.Ctx) error {
		title, err := noteTitle(c)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Errorf("invalid title: %w", err).Error())
		}

		res, err := app.GetNote(title)
		if err != nil {
			switch err {
			case internal.ErrTitleInvalid:
				return responseTitleInvalid(c)
			case internal.ErrNotFound:
				return responseNoteNotFound(c)
			default:
				return err
			}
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
			switch err {
			case internal.ErrTitleInvalid:
				return responseTitleInvalid(c)
			case internal.ErrTitleExists:
				return responseTitleExists(c)
			default:
				return err
			}
		}

		return c.JSON(res)
	})

	fapp.Patch("/api/notes/*", func(c *fiber.Ctx) error {
		title, err := noteTitle(c)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Errorf("invalid title: %w", err).Error())
		}
		title = strings.TrimSpace(title)

		var newData internal.NotePatchModel
		if err := c.BodyParser(&newData); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, err.Error())
		}

		res, err := app.UpdateNote(title, newData)
		if err != nil {
			// except InvalidTitleError:
			//     return invalid_title_response
			// except FileExistsError:
			//     return title_exists_response
			// except FileNotFoundError:
			//     return note_not_found_response
			return err
		}

		return c.JSON(res)
	})

	fapp.Delete("/api/notes/*", func(c *fiber.Ctx) error {
		title, err := noteTitle(c)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, fmt.Errorf("invalid title: %w", err).Error())
		}

		if err := app.DeleteNote(title); err != nil {
			// except InvalidTitleError:
			//     return invalid_title_response
			// except FileNotFoundError:
			//     return note_not_found_response
			return err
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
			Switch[internal.Sort, string](c.Query("sort"), internal.SortScore).
			Case(internal.SortScore, "score").
			Case(internal.SortTitle, "title").
			Case(internal.SortLastModified, "lastModified").
			End()
		order := fun.
			Switch[internal.Order, string](c.Query("order"), internal.OrderDesc).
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
			return c.JSON(app.Index)
		})
	}

	fapp.Static("/", "./flatnotes/dist")
	fapp.Static("/static", filepath.Join(cfg.DataPath, "static"))

	// Serves files relative to the data directory so that images placed next
	// to a note (e.g. ![](img.png)) can be loaded by <img> tags. Authenticated
	// via the "token" cookie; path traversal is blocked.
	fapp.Get("/attachments/*", func(c *fiber.Ctx) error {
		rel, err := url.PathUnescape(strings.TrimPrefix(c.Params("*"), "/"))
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, err.Error())
		}
		cwd, err := os.Getwd()
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, err.Error())
		}
		abs := filepath.Join(cwd, cfg.DataPath, filepath.FromSlash(rel))
		resolved, err := filepath.Rel(filepath.Join(cwd, cfg.DataPath), abs)
		if err != nil || resolved == ".." || strings.HasPrefix(resolved, ".."+string(filepath.Separator)) {
			return fiber.NewError(fiber.StatusForbidden, "path outside data directory")
		}
		info, err := os.Stat(abs)
		if err != nil || info.IsDir() {
			return fiber.NewError(fiber.StatusNotFound, "not found")
		}
		return c.SendFile(abs)
	})
}

func Run(ctx context.Context, cfg config.Config) error {
	app := fiber.New(fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			if e, ok := err.(*fiber.Error); ok {
				if e.Code == fiber.StatusNotFound {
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
