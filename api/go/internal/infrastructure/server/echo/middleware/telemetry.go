package middleware

import (
	echov4 "github.com/labstack/echo/v4"

	"github.com/heyhusen/playground/api/go/internal/infrastructure/telemetry"
)

// Telemetry starts a server span for every request and propagates W3C trace
// context into the handler. Echo has already matched the route at this point,
// so c.Path() is the low-cardinality route pattern.
func Telemetry(next echov4.HandlerFunc) echov4.HandlerFunc {
	return func(c echov4.Context) error {
		path := c.Path()
		if path == "" {
			path = c.Request().URL.Path
		}

		ctx, request := telemetry.StartRequest(
			c.Request().Context(),
			c.Request().Method,
			path,
			c.Request().Header,
		)
		c.SetRequest(c.Request().WithContext(ctx))

		err := next(c)
		status := c.Response().Status
		telemetry.LogRequest(request.Ctx, c.Request().Method, path, status, request.Elapsed(), err)
		request.End(status, err)

		return err
	}
}
