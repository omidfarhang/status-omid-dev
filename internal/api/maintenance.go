package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

type maintenanceWindowWriteRequest struct {
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	StartsAt        string   `json:"starts_at"`
	EndsAt          string   `json:"ends_at"`
	Timezone        string   `json:"timezone"`
	Recurrence      string   `json:"recurrence"`
	RecurrenceUntil *string  `json:"recurrence_until"`
	Enabled         *bool    `json:"enabled"`
	CheckIDs        []int64  `json:"check_ids"`
}

func parseRFC3339(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t, err = time.Parse(time.RFC3339, s)
	}
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}

func parseMaintenanceWrite(req maintenanceWindowWriteRequest) (store.CreateMaintenanceWindowInput, error) {
	starts, err := parseRFC3339(req.StartsAt)
	if err != nil {
		return store.CreateMaintenanceWindowInput{}, errors.New("starts_at must be RFC3339")
	}
	ends, err := parseRFC3339(req.EndsAt)
	if err != nil {
		return store.CreateMaintenanceWindowInput{}, errors.New("ends_at must be RFC3339")
	}
	var recUntil *time.Time
	if req.RecurrenceUntil != nil && *req.RecurrenceUntil != "" {
		u, err := parseRFC3339(*req.RecurrenceUntil)
		if err != nil {
			return store.CreateMaintenanceWindowInput{}, errors.New("recurrence_until must be RFC3339")
		}
		recUntil = &u
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	return store.CreateMaintenanceWindowInput{
		Title:           req.Title,
		Description:     req.Description,
		StartsAt:        starts,
		EndsAt:          ends,
		Timezone:        req.Timezone,
		Recurrence:      req.Recurrence,
		RecurrenceUntil: recUntil,
		Enabled:         enabled,
		CheckIDs:        req.CheckIDs,
	}, nil
}

func (s *Server) reevaluateMaintenanceChecks(r *http.Request, w *models.MaintenanceWindow) {
	if s.Scheduler == nil || w == nil {
		return
	}
	ids := w.CheckIDs
	if len(ids) == 0 {
		list, _, err := s.Store.ListChecks(r.Context(), store.ListChecksFilter{})
		if err != nil {
			return
		}
		ids = make([]int64, 0, len(list))
		for _, c := range list {
			ids = append(ids, c.ID)
		}
	}
	for _, id := range ids {
		_ = s.Scheduler.ReevaluateCheck(r.Context(), id)
	}
}

// HandleListMaintenanceWindows lists scheduled windows.
// Optional limit/offset paginate; omit limit for the full accessible set (calendar).
func (s *Server) HandleListMaintenanceWindows(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePageParams(r)
	f := store.ListMaintenanceWindowsFilter{Limit: limit, Offset: offset}
	if u, ok := UserFromContext(r.Context()); ok && !u.IsAdmin() {
		f.ApplyTeamACL = true
		f.TeamIDs = u.TeamIDs
	}
	list, total, err := s.Store.ListMaintenanceWindows(r.Context(), f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list maintenance windows")
		return
	}
	list, err = s.scopeMaintenanceList(r, list)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list maintenance windows")
		return
	}
	writePage(w, list, total, limit, offset)
}

// HandleGetMaintenanceWindow returns one window.
func (s *Server) HandleGetMaintenanceWindow(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	win, err := s.Store.GetMaintenanceWindow(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "maintenance window not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load maintenance window")
		return
	}
	scoped, err := s.scopeMaintenanceList(r, []models.MaintenanceWindow{*win})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load maintenance window")
		return
	}
	if len(scoped) == 0 {
		writeError(w, http.StatusNotFound, "maintenance window not found")
		return
	}
	writeJSON(w, http.StatusOK, scoped[0])
}

func (s *Server) scopeMaintenanceList(r *http.Request, list []models.MaintenanceWindow) ([]models.MaintenanceWindow, error) {
	u, ok := UserFromContext(r.Context())
	if !ok || u.IsAdmin() {
		return list, nil
	}
	checks, _, err := s.Store.ListChecks(r.Context(), store.ListChecksFilter{
		ApplyTeamACL: true,
		TeamIDs:      u.TeamIDs,
	})
	if err != nil {
		return nil, err
	}
	allowed := accessibleCheckIDs(checks)
	return filterMaintenanceForUser(u, list, allowed), nil
}

// HandleCreateMaintenanceWindow creates a window and reevaluates affected checks.
func (s *Server) HandleCreateMaintenanceWindow(w http.ResponseWriter, r *http.Request) {
	var req maintenanceWindowWriteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	in, err := parseMaintenanceWrite(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	win, err := s.Store.CreateMaintenanceWindow(r.Context(), in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.reevaluateMaintenanceChecks(r, win)
	writeJSON(w, http.StatusCreated, win)
}

// HandleUpdateMaintenanceWindow updates a window and reevaluates affected checks.
func (s *Server) HandleUpdateMaintenanceWindow(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req maintenanceWindowWriteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	in, err := parseMaintenanceWrite(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	prev, _ := s.Store.GetMaintenanceWindow(r.Context(), id)
	win, err := s.Store.UpdateMaintenanceWindow(r.Context(), id, store.UpdateMaintenanceWindowInput{
		Title:           in.Title,
		Description:     in.Description,
		StartsAt:        in.StartsAt,
		EndsAt:          in.EndsAt,
		Timezone:        in.Timezone,
		Recurrence:      in.Recurrence,
		RecurrenceUntil: in.RecurrenceUntil,
		Enabled:         in.Enabled,
		CheckIDs:        in.CheckIDs,
	})
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "maintenance window not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// Reevaluate previous and new check sets so removed checks leave maintenance.
	if prev != nil {
		s.reevaluateMaintenanceChecks(r, prev)
	}
	s.reevaluateMaintenanceChecks(r, win)
	writeJSON(w, http.StatusOK, win)
}

// HandleDeleteMaintenanceWindow deletes a window and reevaluates affected checks.
func (s *Server) HandleDeleteMaintenanceWindow(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}
	prev, err := s.Store.GetMaintenanceWindow(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "maintenance window not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load maintenance window")
		return
	}
	if err := s.Store.DeleteMaintenanceWindow(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete maintenance window")
		return
	}
	s.reevaluateMaintenanceChecks(r, prev)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
