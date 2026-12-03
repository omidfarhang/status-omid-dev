package api_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func setupAdmin(t *testing.T, h http.Handler) string {
	t.Helper()
	body := bytes.NewBufferString(`{"username":"admin","password":"password123"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/setup", body)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		body = bytes.NewBufferString(`{"username":"admin","password":"password123"}`)
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPost, "/api/login", body)
		h.ServeHTTP(rec, req)
	}
	cookie := firstCookie(rec, "status_session")
	if cookie == "" {
		t.Fatalf("expected session cookie; status=%d body=%s", rec.Code, rec.Body.String())
	}
	return cookie
}

func TestPublicBrandingAndSettingsPatch(t *testing.T) {
	h := newTestServer(t)
	cookie := setupAdmin(t, h)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/public/branding", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("public branding status=%d", rec.Code)
	}
	var branding map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &branding)
	if branding["brand_name"] != "" || branding["logo_url"] != "" {
		t.Fatalf("expected empty branding, got %#v", branding)
	}

	patch := bytes.NewBufferString(`{
		"brand_name":"Acme Status",
		"logo_url":"/media/logo.png",
		"favicon_url":"https://cdn.example.com/favicon.ico"
	}`)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/settings", patch)
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch settings status=%d body=%s", rec.Code, rec.Body.String())
	}
	var settings map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &settings)
	if settings["brand_name"] != "Acme Status" || settings["logo_url"] != "/media/logo.png" {
		t.Fatalf("settings=%#v", settings)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/public/branding", nil)
	h.ServeHTTP(rec, req)
	_ = json.Unmarshal(rec.Body.Bytes(), &branding)
	if branding["brand_name"] != "Acme Status" || branding["favicon_url"] != "https://cdn.example.com/favicon.ico" {
		t.Fatalf("branding after patch=%#v", branding)
	}
}

func TestMediaUploadAndServe(t *testing.T) {
	h := newTestServer(t)
	cookie := setupAdmin(t, h)

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("file", "logo.png")
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	if err := png.Encode(part, img); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/media", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	url := out["url"]
	if !strings.HasPrefix(url, "/media/") || !strings.HasSuffix(url, ".png") {
		t.Fatalf("url=%q", url)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, url, nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("serve status=%d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "image/png") {
		t.Fatalf("content-type=%q", ct)
	}
	if _, err := io.ReadAll(rec.Body); err != nil {
		t.Fatal(err)
	}

	// Reject non-image
	var bad bytes.Buffer
	bw := multipart.NewWriter(&bad)
	bpart, _ := bw.CreateFormFile("file", "note.txt")
	_, _ = bpart.Write([]byte("hello world not an image"))
	_ = bw.Close()
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/media", &bad)
	req.Header.Set("Content-Type", bw.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "status_session", Value: cookie})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for text upload, got %d body=%s", rec.Code, rec.Body.String())
	}
}
