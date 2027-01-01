package middleware

import (
	"net/http"
	"time"

	"blob/src/lib/logger"

	"github.com/fatih/color"
)

// statusWriter captures the response status code and bytes written.
type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	n, err := w.ResponseWriter.Write(b)
	w.bytes += int64(n)
	return n, err
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// AccessLog logs detailed HTTP request metadata: method, URI, status, client IP, duration, response size, host, protocol, and user-agent.
func AccessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)

		durMs := float64(time.Since(start).Microseconds()) / 1000.0
		msg := "%s <cyan>%s</> %s <dim>ip=%s dur=%.3fms size=%d B host=%s proto=%s ua=%q</dim>"
		logger.HTTP.Info(msg,
			method(r.Method),
			r.URL.RequestURI(),
			logger.StatusCode(sw.status),
			clientIP(r),
			durMs,
			sw.bytes,
			r.Host,
			r.Proto,
			r.UserAgent(),
		)
	})
}

func method(m string) string {
	attr := color.FgCyan

	switch m {
	case "GET":
		attr = color.FgGreen
	case "POST":
		attr = color.FgYellow
	case "PUT":
		attr = color.FgBlue
	case "PATCH":
		attr = color.FgMagenta
	case "DELETE":
		attr = color.FgRed
	}

	return color.New(attr, color.Bold).Sprint(m)
}
