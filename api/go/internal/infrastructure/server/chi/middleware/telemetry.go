package middleware

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/heyhusen/playground/api/go/internal/infrastructure/telemetry"
)

// statusRecorder captures the response status so it can be attached to the
// span and the HTTP metrics after the handler has run.
type statusRecorder struct {
	http.ResponseWriter

	status int
}

func (w *statusRecorder) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}

	w.ResponseWriter.WriteHeader(code)
}

func (w *statusRecorder) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}

	return w.ResponseWriter.Write(body)
}

func (w *statusRecorder) statusCode() int {
	if w.status == 0 {
		return http.StatusOK
	}

	return w.status
}

// Telemetry starts a server span for every request and propagates W3C trace
// context into the handler so repository/cache/storage calls become children.
func Telemetry(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, request := telemetry.StartRequest(r.Context(), r.Method, r.URL.Path, r.Header)

		recorder := &statusRecorder{ResponseWriter: w}
		defer func() {
			status := recorder.statusCode()
			telemetry.LogRequest(request.Ctx, r.Method, r.URL.Path, status, request.Elapsed(), nil)
			request.End(status, nil)
		}()

		next.ServeHTTP(recorder, r.WithContext(ctx))

		if pattern := chi.RouteContext(ctx).RoutePattern(); pattern != "" {
			request.SetRouteName(r.Method, pattern)
		}
	})
}
