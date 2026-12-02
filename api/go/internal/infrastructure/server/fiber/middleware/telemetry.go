package middleware

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/heyhusen/playground/api/go/internal/infrastructure/telemetry"
)

// Telemetry starts a server span for every request and stores the extracted
// trace context on the Fiber context so handlers pass it to the use cases.
func Telemetry(c fiber.Ctx) error {
	headers := make(http.Header)
	for key, value := range c.Request().Header.All() {
		headers.Add(string(key), string(value))
	}

	ctx, request := telemetry.StartRequest(c.Context(), c.Method(), c.Path(), headers)
	c.SetContext(ctx)

	err := c.Next()
	status := c.Response().StatusCode()
	telemetry.LogRequest(request.Ctx, c.Method(), c.Path(), status, request.Elapsed(), err)
	request.End(status, err)

	return err
}
