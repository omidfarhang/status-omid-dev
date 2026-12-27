package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func requestHost(r *http.Request) string {
	if xf := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); xf != "" {
		return store.NormalizeStatusPageHost(xf)
	}
	return store.NormalizeStatusPageHost(r.Host)
}

func parsePublicStatusOpts(r *http.Request) (store.PublicStatusOpts, error) {
	opts := store.PublicStatusOpts{
		SkipEvents: r.URL.Query().Get("include_events") == "false",
		Interval:   r.URL.Query().Get("interval"),
		Window:     r.URL.Query().Get("window"),
		Group:      r.URL.Query().Get("group"),
		Slug:       r.URL.Query().Get("slug"),
		Host:       requestHost(r),
	}
	location, err := store.DisplayLocation(r.URL.Query().Get("timezone"))
	if err != nil {
		return opts, err
	}
	opts.Location = location
	if endRaw := r.URL.Query().Get("end"); endRaw != "" {
		if unix, err := strconv.ParseInt(endRaw, 10, 64); err == nil {
			opts.End = time.Unix(unix, 0).UTC()
		} else if t, err := time.Parse(time.RFC3339Nano, endRaw); err == nil {
			opts.End = t.UTC()
		} else if t, err := time.Parse(time.RFC3339, endRaw); err == nil {
			opts.End = t.UTC()
		} else {
			return opts, errors.New("invalid end time")
		}
	}
	return opts, nil
}

func (s *Server) HandlePublicHistory(w http.ResponseWriter, r *http.Request) {
	if s.Store == nil {
		writeError(w, http.StatusInternalServerError, "store not configured")
		return
	}
	query := r.URL.Query()
	opts := store.PublicHistoryOpts{
		Slug: chi.URLParam(r, "slug"), Host: requestHost(r),
		Preview: query.Get("preview") == "true",
	}
	location, err := store.DisplayLocation(query.Get("timezone"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid timezone")
		return
	}
	opts.Location = location
	if date := query.Get("date"); date != "" {
		parsed, err := time.ParseInLocation(time.DateOnly, date, location)
		if err != nil || parsed.Year() < 1 {
			writeError(w, http.StatusBadRequest, "invalid history date")
			return
		}
		opts.Date = parsed
	}
	if offset := query.Get("offset"); offset != "" {
		parsed, err := strconv.Atoi(offset)
		if err != nil || parsed < 0 || parsed%store.PublicHistoryPageDays != 0 {
			writeError(w, http.StatusBadRequest, "invalid history offset")
			return
		}
		opts.Offset = parsed
	}
	out, err := s.Store.ReadPublicHistory(r.Context(), time.Now(), opts)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "status page not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load status history")
		return
	}
	w.Header().Set("Cache-Control", publicStatusCacheControl)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) HandlePublicIncident(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "incident not found")
		return
	}
	if s.Store == nil {
		writeError(w, http.StatusInternalServerError, "store not configured")
		return
	}
	out, err := s.Store.ReadPublicIncident(r.Context(), r.URL.Query().Get("slug"), requestHost(r), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "incident not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load incident")
		return
	}
	w.Header().Set("Cache-Control", publicStatusCacheControl)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) writePublicStatus(w http.ResponseWriter, r *http.Request, opts store.PublicStatusOpts) {
	if s.Store == nil {
		writeError(w, http.StatusInternalServerError, "store not configured")
		return
	}
	payload, err := s.Store.PublicStatusWithOpts(r.Context(), time.Now().UTC(), opts)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "status page not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load public status")
		return
	}
	needs, _ := s.Auth.NeedsSetup(r.Context())
	payload.SetupNeeded = needs
	if needs && len(payload.Components) == 0 {
		payload.Message = "Monitoring is being configured."
	}
	// Short shared/browser cache so repeat polls (and any edge cache) avoid hitting the DB every request.
	// Keep under the minimum public refresh interval (10s).
	w.Header().Set("Cache-Control", publicStatusCacheControl)
	writeJSON(w, http.StatusOK, payload)
}

// HandlePublicStatus returns the GitHub Status–like public payload (no auth).
// Resolves page by ?slug=, else custom Host / X-Forwarded-Host, else the default page.
func (s *Server) HandlePublicStatus(w http.ResponseWriter, r *http.Request) {
	opts, err := parsePublicStatusOpts(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.writePublicStatus(w, r, opts)
}

// HandlePublicStatusBySlug returns public status for a page slug.
func (s *Server) HandlePublicStatusBySlug(w http.ResponseWriter, r *http.Request) {
	opts, err := parsePublicStatusOpts(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	opts.Slug = chi.URLParam(r, "slug")
	opts.Host = "" // path slug wins; ignore host mapping
	s.writePublicStatus(w, r, opts)
}

// HandleGetStatusPage returns the default status-page config (legacy; auth required).
func (s *Server) HandleGetStatusPage(w http.ResponseWriter, r *http.Request) {
	if s.Store == nil {
		writeError(w, http.StatusInternalServerError, "store not configured")
		return
	}
	cfg, err := s.Store.GetStatusPageConfig(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load status page")
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

type statusPageWriteRequest struct {
	Slug       string                     `json:"slug"`
	Title      string                     `json:"title"`
	Blurb      string                     `json:"blurb"`
	IsDefault  *bool                      `json:"is_default"`
	CustomHost string                     `json:"custom_host"`
	LogoURL    string                     `json:"logo_url"`
	FaviconURL string                     `json:"favicon_url"`
	CheckIDs   []int64                    `json:"check_ids"`
	Settings   *models.StatusPageSettings `json:"settings"`
}

func statusPageWriteFromRequest(req statusPageWriteRequest, existing *models.StatusPageConfig) store.StatusPageWriteInput {
	if req.CheckIDs == nil {
		req.CheckIDs = []int64{}
	}
	in := store.StatusPageWriteInput{
		Slug:       req.Slug,
		Title:      req.Title,
		Blurb:      req.Blurb,
		CustomHost: req.CustomHost,
		LogoURL:    req.LogoURL,
		FaviconURL: req.FaviconURL,
		CheckIDs:   req.CheckIDs,
		Settings:   models.DefaultStatusPageSettings(),
	}
	if req.IsDefault != nil {
		in.IsDefault = *req.IsDefault
	} else if existing != nil {
		in.IsDefault = existing.IsDefault
	}
	if req.Settings != nil {
		in.Settings = *req.Settings
	} else if existing != nil {
		in.Settings = existing.Settings
	}
	if in.Slug == "" && existing != nil {
		in.Slug = existing.Slug
	}
	return in
}

// HandlePutStatusPage updates the default page (legacy; auth required).
func (s *Server) HandlePutStatusPage(w http.ResponseWriter, r *http.Request) {
	if s.Store == nil {
		writeError(w, http.StatusInternalServerError, "store not configured")
		return
	}
	var req statusPageWriteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if req.CheckIDs == nil {
		req.CheckIDs = []int64{}
	}
	cfgIn := models.StatusPageConfig{
		Title:    req.Title,
		Blurb:    req.Blurb,
		CheckIDs: req.CheckIDs,
		Settings: models.DefaultStatusPageSettings(),
	}
	if req.Settings != nil {
		cfgIn.Settings = *req.Settings
	} else if existing, err := s.Store.GetStatusPageConfig(r.Context()); err == nil {
		cfgIn.Settings = existing.Settings
	}
	cfg, err := s.Store.UpdateStatusPageConfig(r.Context(), cfgIn)
	if err != nil {
		s.writeStatusPageWriteError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

// HandleListStatusPages lists all public status pages.
// Optional limit/offset paginate; omit limit for the full set.
func (s *Server) HandleListStatusPages(w http.ResponseWriter, r *http.Request) {
	if s.Store == nil {
		writeError(w, http.StatusInternalServerError, "store not configured")
		return
	}
	limit, offset := parsePageParams(r)
	list, total, err := s.Store.ListStatusPages(r.Context(), store.ListStatusPagesFilter{Limit: limit, Offset: offset})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list status pages")
		return
	}
	writePage(w, list, total, limit, offset)
}

// HandleGetStatusPageByID returns one status page by id.
func (s *Server) HandleGetStatusPageByID(w http.ResponseWriter, r *http.Request) {
	if s.Store == nil {
		writeError(w, http.StatusInternalServerError, "store not configured")
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	cfg, err := s.Store.GetStatusPage(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "status page not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load status page")
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

// HandleCreateStatusPage creates a public status page.
func (s *Server) HandleCreateStatusPage(w http.ResponseWriter, r *http.Request) {
	if s.Store == nil {
		writeError(w, http.StatusInternalServerError, "store not configured")
		return
	}
	var req statusPageWriteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	in := statusPageWriteFromRequest(req, nil)
	if req.IsDefault == nil {
		in.IsDefault = false
	}
	cfg, err := s.Store.CreateStatusPage(r.Context(), in)
	if err != nil {
		s.writeStatusPageWriteError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, cfg)
}

// HandleUpdateStatusPage updates a public status page by id.
func (s *Server) HandleUpdateStatusPage(w http.ResponseWriter, r *http.Request) {
	if s.Store == nil {
		writeError(w, http.StatusInternalServerError, "store not configured")
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	existing, err := s.Store.GetStatusPage(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "status page not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load status page")
		return
	}
	var req statusPageWriteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	in := statusPageWriteFromRequest(req, existing)
	cfg, err := s.Store.UpdateStatusPage(r.Context(), id, in)
	if err != nil {
		s.writeStatusPageWriteError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

// HandleDeleteStatusPage deletes a non-default status page.
func (s *Server) HandleDeleteStatusPage(w http.ResponseWriter, r *http.Request) {
	if s.Store == nil {
		writeError(w, http.StatusInternalServerError, "store not configured")
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := s.Store.DeleteStatusPage(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "status page not found")
			return
		}
		if errors.Is(err, store.ErrStatusPageLastDefault) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete status page")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) writeStatusPageWriteError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "status page not found")
	case errors.Is(err, store.ErrStatusPageSlugTaken):
		writeError(w, http.StatusConflict, "slug already in use")
	case errors.Is(err, store.ErrStatusPageHostTaken):
		writeError(w, http.StatusConflict, "custom host already in use")
	case errors.Is(err, store.ErrStatusPageLastDefault):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		writeError(w, http.StatusBadRequest, err.Error())
	}
}
