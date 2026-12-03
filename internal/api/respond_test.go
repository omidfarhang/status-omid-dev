package api

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeJSONRejectsOversizedBody(t *testing.T) {
	t.Parallel()
	body := `{"x":"` + strings.Repeat("a", maxJSONBodyBytes) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	var dst map[string]string
	err := decodeJSON(req, &dst)
	if err == nil {
		t.Fatal("expected error for oversized JSON body")
	}
	var maxErr *http.MaxBytesError
	if !errors.As(err, &maxErr) && !errors.Is(err, io.ErrUnexpectedEOF) {
		// MaxBytesReader may surface as MaxBytesError or a decode wrap of it.
		if !strings.Contains(err.Error(), "http: request body too large") &&
			!strings.Contains(err.Error(), "request body too large") {
			t.Fatalf("expected body-too-large error, got %v", err)
		}
	}
}

func TestDecodeJSONAcceptsSmallBody(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"ok"}`))
	var dst struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(req, &dst); err != nil {
		t.Fatal(err)
	}
	if dst.Name != "ok" {
		t.Fatalf("name=%q", dst.Name)
	}
}

func TestDecodeJSONAllowEmpty(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest(http.MethodPost, "/", http.NoBody)
	var dst struct {
		Status string `json:"status"`
	}
	if err := decodeJSONAllowEmpty(req, &dst); err != nil {
		t.Fatal(err)
	}
	if dst.Status != "" {
		t.Fatalf("expected zero value, got %+v", dst)
	}
}
