package api

import (
	"net/http"

	"github.com/omidfarhang/status-omid-dev/internal/media"
)

// HandleUploadMedia accepts multipart image uploads (admin only).
func (s *Server) HandleUploadMedia(w http.ResponseWriter, r *http.Request) {
	if s.Media == nil {
		writeError(w, http.StatusServiceUnavailable, "media store not configured")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, media.MaxUploadBytes+512*1024)
	if err := r.ParseMultipartForm(media.MaxUploadBytes + 512*1024); err != nil {
		writeError(w, http.StatusBadRequest, "invalid multipart body")
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file field is required")
		return
	}
	defer file.Close()

	ct := hdr.Header.Get("Content-Type")
	url, err := s.Media.Save(file, ct, hdr.Filename)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"url": url})
}
