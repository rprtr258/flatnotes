package infra

import (
	"errors"
	"os"

	"github.com/gofiber/fiber/v2"

	"github.com/rprtr258/wildpaper/internal"
	"github.com/rprtr258/wildpaper/internal/query"
)

func registerProgramRoutes(fapp *fiber.App, app *internal.App) {
	doctor := func(c *fiber.Ctx, external bool) error {
		s, err := app.Snapshot(c.UserContext(), external)
		if errors.Is(err, internal.ErrExternalDisabled) {
			return fiber.NewError(403, err.Error())
		}
		if err != nil {
			return err
		}
		c.Set("Cache-Control", "no-store")
		state := app.Configuration()
		var unusedBytes int64
		for _, file := range s.Tables["files"] {
			if file["references"] == 0 {
				unusedBytes += file["size"].(int64)
			}
		}
		return c.JSON(fiber.Map{
			"incomplete":      s.Incomplete,
			"unusedBytes":     unusedBytes,
			"diagnostics":     s.Tables["diagnostics"],
			"externalAllowed": state.Settings.Doctor.ExternalLinks && os.Getenv("WILDPAPER_ALLOW_EXTERNAL_CHECKS") == "1",
			"fallback":        state.Fallback,
		})
	}
	fapp.Get("/api/doctor", func(c *fiber.Ctx) error { return doctor(c, false) })
	fapp.Post("/api/doctor/external", func(c *fiber.Ctx) error { return doctor(c, true) })
	fapp.Post("/api/query", func(c *fiber.Ctx) error {
		var req struct {
			Text    string
			Current string
			Blocks  []string
		}
		if err := c.BodyParser(&req); err != nil {
			return fiber.ErrBadRequest
		}
		if len(req.Blocks) > 64 {
			return fiber.ErrRequestEntityTooLarge
		}
		s, err := app.Snapshot(c.UserContext(), false)
		if err != nil {
			return err
		}
		if req.Blocks == nil {
			result, err := query.Run(req.Text, s.Tables, req.Current)
			if err != nil {
				return c.Status(422).JSON(fiber.Map{"message": err.Error()})
			}
			return c.JSON(result)
		}
		results := make([]any, len(req.Blocks))
		for i, text := range req.Blocks {
			result, err := query.Run(text, s.Tables, req.Current)
			if err != nil {
				results[i] = fiber.Map{"message": err.Error()}
			} else {
				results[i] = result
			}
		}
		return c.JSON(results)
	})
	fapp.Post("/api/tasks/set", func(c *fiber.Ctx) error {
		var req struct {
			Note     string
			Revision string
			Line     int
			Done     *bool
		}
		if err := c.BodyParser(&req); err != nil || req.Done == nil || req.Line < 1 {
			return fiber.ErrBadRequest
		}
		err := app.SetTask(req.Note, req.Revision, req.Line, *req.Done)
		if errors.Is(err, internal.ErrStaleTask) {
			return c.Status(409).JSON(fiber.Map{"message": err.Error()})
		}
		if err != nil {
			return noteError(c, err)
		}
		return c.SendStatus(204)
	})
}
