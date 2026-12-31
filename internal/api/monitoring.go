package api

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/omidfarhang/status-omid-dev/internal/models"
	"github.com/omidfarhang/status-omid-dev/internal/store"
)

func (server *Server) handleMonitoring(response http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	filter := store.MonitoringFilter{Sort: query.Get("sort"), Desc: query.Get("direction") == "desc"}
	options, valid := parseStatsOptions(response, request)
	if !valid {
		return
	}
	filter.Options = options
	filter.ProblemsOnly = query.Get("problems") == "1"
	filter.Limit, filter.Offset = parsePageParams(request)
	if filter.Limit == 0 {
		filter.Limit = 50
	}
	if filter.Options.Window == "" {
		filter.Options.Window = "24h"
	}
	switch filter.Options.Window {
	case "custom":
		if options.From.IsZero() || !options.End.IsZero() || options.To.After(time.Now().Add(time.Minute)) {
			writeError(response, http.StatusBadRequest, "invalid custom range")
			return
		}
	case "1h", "3h", "6h", "24h", "7d", "30d", "90d", "1y":
	default:
		writeError(response, http.StatusBadRequest, "invalid window")
		return
	}
	for _, key := range []string{"check_id", "agent_id"} {
		if query.Get(key) == "" {
			continue
		}
		id, err := strconv.ParseInt(query.Get(key), 10, 64)
		if err != nil || id <= 0 {
			writeError(response, http.StatusBadRequest, "invalid "+key)
			return
		}
		if key == "check_id" {
			filter.CheckID = id
		} else {
			filter.AgentID = &id
		}
	}
	user, ok := UserFromContext(request.Context())
	if !ok {
		writeError(response, http.StatusUnauthorized, "unauthorized")
		return
	}
	filter.ApplyTeamACL = !user.IsAdmin()
	filter.TeamIDs = user.TeamIDs
	now := time.Now().In(options.Location)
	bounds, err := filter.Range(now)
	if err != nil {
		writeError(response, http.StatusBadRequest, "invalid range")
		return
	}
	if query.Get("history") == "1" {
		if filter.CheckID == 0 || filter.AgentID == nil {
			writeError(response, http.StatusBadRequest, "check_id and agent_id are required")
			return
		}
		stats, err := server.Store.MonitoringHistory(request.Context(), filter, now)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(response, http.StatusNotFound, "not found")
			return
		}
		if err != nil {
			writeError(response, http.StatusInternalServerError, "failed to load history")
			return
		}
		writeJSON(response, http.StatusOK, stats)
		return
	}
	items, total, err := server.Store.ListMonitoring(request.Context(), filter, bounds)
	if err != nil {
		writeError(response, http.StatusInternalServerError, "failed to load monitoring")
		return
	}
	writeJSON(response, http.StatusOK, struct {
		models.Page[store.MonitoringRow]
		store.MonitoringRange
		RetentionDays int `json:"retention_days"`
	}{
		Page:            models.NewPage(items, total, filter.Limit, filter.Offset),
		MonitoringRange: bounds,
		RetentionDays:   server.Store.RetentionDays(request.Context(), server.Cfg.RetentionDays),
	})
}
