package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakePinger struct{ err error }

func (f fakePinger) PingContext(context.Context) error { return f.err }

func newTest(t *testing.T, dbErr error, mlStatus int) http.Handler {
	t.Helper()
	ml := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(mlStatus)
	}))
	t.Cleanup(ml.Close)
	return New(Deps{
		DB: fakePinger{dbErr}, MLURL: ml.URL, AllowedOrigin: "https://app.example",
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
}

func TestHealth(t *testing.T) {
	cases := []struct {
		name  string
		dbErr error
		ml    int
		want  int
	}{
		{"all ok", nil, 200, 200},
		{"db down", errors.New("x"), 200, 503},
		{"ml down", nil, 500, 503},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			newTest(t, c.dbErr, c.ml).ServeHTTP(rec, httptest.NewRequest("GET", "/health", nil))
			if rec.Code != c.want {
				t.Fatalf("got %d want %d: %s", rec.Code, c.want, rec.Body)
			}
		})
	}
}

func TestCORS(t *testing.T) {
	h := newTest(t, nil, 200)

	req := httptest.NewRequest("OPTIONS", "/health", nil)
	req.Header.Set("Origin", "https://app.example")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 204 || rec.Header().Get("Access-Control-Allow-Origin") != "https://app.example" {
		t.Fatalf("allowed origin: %d %v", rec.Code, rec.Header())
	}

	req = httptest.NewRequest("GET", "/health", nil)
	req.Header.Set("Origin", "https://evil.example")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("foreign origin must not get CORS headers")
	}
}
