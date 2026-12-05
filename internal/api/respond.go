package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

// Cap for JSON request bodies on API / agent routes (DoS mitigation).
const maxJSONBodyBytes = 1 << 20 // 1 MiB

type errorBody struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorBody{Error: msg})
}

// parsePageParams reads optional limit/offset. Absent or zero limit means unlimited.
func parsePageParams(r *http.Request) (limit, offset int) {
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = n
		}
	}
	return store.NormalizePage(limit, offset)
}

func writePage[T any](w http.ResponseWriter, items []T, total, limit, offset int) {
	writeJSON(w, http.StatusOK, models.NewPage(items, total, limit, offset))
}

func limitJSONBody(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	limitJSONBody(nil, r)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

// decodeJSONAllowEmpty is like decodeJSON but treats an empty body as success
// (dst left at zero value). Used by endpoints that accept optional JSON.
func decodeJSONAllowEmpty(r *http.Request, dst any) error {
	defer r.Body.Close()
	limitJSONBody(nil, r)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	err := dec.Decode(dst)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}
