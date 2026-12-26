package store

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

var (
	validStatusIntervals = map[string]struct{}{
		models.StatusIntervalRealtime: {},
		models.StatusInterval1m:       {},
		models.StatusInterval5m:       {},
		models.StatusInterval15m:      {},
		models.StatusInterval1h:       {},
		models.StatusInterval1d:       {},
	}
	validStatusWindows = map[string]struct{}{
		models.StatusWindow1h:  {},
		models.StatusWindow3h:  {},
		models.StatusWindow6h:  {},
		models.StatusWindow12h: {},
		models.StatusWindow24h: {},
		models.StatusWindow7d:  {},
		models.StatusWindow30d: {},
		models.StatusWindow90d: {},
	}
	// Max sensible window duration per interval (guards huge strips).
	maxWindowForInterval = map[string]time.Duration{
		models.StatusIntervalRealtime: 24 * time.Hour,
		models.StatusInterval1m:       24 * time.Hour,
		models.StatusInterval5m:       7 * 24 * time.Hour,
		models.StatusInterval15m:      30 * 24 * time.Hour,
		models.StatusInterval1h:       30 * 24 * time.Hour,
		models.StatusInterval1d:       90 * 24 * time.Hour,
	}
	slugNonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

	// Canonical display/save order (finest→coarsest / shortest→longest).
	statusIntervalOrder = []string{
		models.StatusIntervalRealtime,
		models.StatusInterval1m,
		models.StatusInterval5m,
		models.StatusInterval15m,
		models.StatusInterval1h,
		models.StatusInterval1d,
	}
	statusWindowOrder = []string{
		models.StatusWindow1h,
		models.StatusWindow3h,
		models.StatusWindow6h,
		models.StatusWindow12h,
		models.StatusWindow24h,
		models.StatusWindow7d,
		models.StatusWindow30d,
		models.StatusWindow90d,
	}
	publicIntervalByWindow = map[string]string{
		models.StatusWindow1h:  models.StatusInterval1m,
		models.StatusWindow3h:  models.StatusInterval3m,
		models.StatusWindow6h:  models.StatusInterval5m,
		models.StatusWindow12h: models.StatusInterval10m,
		models.StatusWindow24h: models.StatusInterval15m,
		models.StatusWindow7d:  models.StatusInterval3h,
		models.StatusWindow30d: models.StatusInterval6h,
		models.StatusWindow90d: models.StatusInterval1d,
	}
)

// MaxWindowForInterval returns the max lookback allowed for a history interval.
func MaxWindowForInterval(interval string) (time.Duration, bool) {
	d, ok := maxWindowForInterval[interval]
	return d, ok
}

// NormalizeStatusPageSettings validates and fills defaults for main status page settings.
// publishedCheckIDs constrains group membership when non-nil.
func NormalizeStatusPageSettings(in models.StatusPageSettings, publishedCheckIDs []int64) (models.StatusPageSettings, error) {
	out := models.DefaultStatusPageSettings()

	out.RefreshIntervalSec = in.RefreshIntervalSec
	if out.RefreshIntervalSec <= 0 {
		out.RefreshIntervalSec = 30
	}
	if out.RefreshIntervalSec < 10 {
		out.RefreshIntervalSec = 10
	}
	if out.RefreshIntervalSec > 3600 {
		out.RefreshIntervalSec = 3600
	}

	out.AllowedIntervals = sortStatusTokens(
		normalizeStringList(in.AllowedIntervals, validStatusIntervals, out.AllowedIntervals),
		statusIntervalOrder,
	)
	out.DefaultInterval = strings.TrimSpace(in.DefaultInterval)
	if out.DefaultInterval == "" {
		out.DefaultInterval = out.AllowedIntervals[0]
	}
	if _, ok := validStatusIntervals[out.DefaultInterval]; !ok {
		return out, fmt.Errorf("invalid default_interval %q", out.DefaultInterval)
	}
	if !containsString(out.AllowedIntervals, out.DefaultInterval) {
		out.AllowedIntervals = sortStatusTokens(append([]string{out.DefaultInterval}, out.AllowedIntervals...), statusIntervalOrder)
	}

	out.AllowedWindows = sortStatusTokens(
		normalizeStringList(in.AllowedWindows, validStatusWindows, out.AllowedWindows),
		statusWindowOrder,
	)
	out.DefaultWindow = strings.TrimSpace(in.DefaultWindow)
	if out.DefaultWindow == "" {
		out.DefaultWindow = out.AllowedWindows[0]
	}
	if _, ok := validStatusWindows[out.DefaultWindow]; !ok {
		return out, fmt.Errorf("invalid default_window %q", out.DefaultWindow)
	}
	if !containsString(out.AllowedWindows, out.DefaultWindow) {
		out.AllowedWindows = sortStatusTokens(append([]string{out.DefaultWindow}, out.AllowedWindows...), statusWindowOrder)
	}

	published := map[int64]struct{}{}
	for _, id := range publishedCheckIDs {
		if id > 0 {
			published[id] = struct{}{}
		}
	}

	seenIDs := map[string]struct{}{}
	out.Groups = make([]models.StatusPageGroup, 0, len(in.Groups))
	for _, g := range in.Groups {
		name := strings.TrimSpace(g.Name)
		if name == "" {
			continue
		}
		id := strings.TrimSpace(g.ID)
		if id == "" {
			id = slugifyGroup(name)
		}
		id = slugifyGroup(id)
		if id == "" {
			id = "group"
		}
		base := id
		for i := 2; ; i++ {
			if _, ok := seenIDs[id]; !ok {
				break
			}
			id = fmt.Sprintf("%s-%d", base, i)
		}
		seenIDs[id] = struct{}{}

		checkIDs := make([]int64, 0, len(g.CheckIDs))
		seenCheck := map[int64]struct{}{}
		for _, cid := range g.CheckIDs {
			if cid <= 0 {
				continue
			}
			if len(published) > 0 {
				if _, ok := published[cid]; !ok {
					continue
				}
			}
			if _, ok := seenCheck[cid]; ok {
				continue
			}
			seenCheck[cid] = struct{}{}
			checkIDs = append(checkIDs, cid)
		}
		out.Groups = append(out.Groups, models.StatusPageGroup{
			ID:            id,
			Name:          name,
			CheckIDs:      checkIDs,
			CompareAgents: g.CompareAgents,
		})
	}
	return out, nil
}

// ResolvePublicHistory picks interval/window/end clamped to settings and retention.
func ResolvePublicHistory(
	settings models.StatusPageSettings,
	interval, window string,
	end time.Time,
	now time.Time,
	retentionDays int,
) (resolvedInterval, resolvedWindow string, rangeStart, rangeEnd time.Time, err error) {
	now = now.UTC()
	if end.IsZero() || end.After(now) {
		end = now
	} else {
		end = end.UTC()
	}

	resolvedWindow = strings.TrimSpace(window)
	if resolvedWindow == "" {
		resolvedWindow = settings.DefaultWindow
	}
	if !containsString(settings.AllowedWindows, resolvedWindow) {
		resolvedWindow = settings.DefaultWindow
	}

	winDur, err := parseStatusWindow(resolvedWindow)
	if err != nil {
		return "", "", time.Time{}, time.Time{}, err
	}
	resolvedInterval = strings.TrimSpace(interval)
	if resolvedInterval == "" {
		resolvedInterval = publicIntervalByWindow[resolvedWindow]
	} else {
		if !containsString(settings.AllowedIntervals, resolvedInterval) {
			resolvedInterval = settings.DefaultInterval
		}
		if maxDur, ok := maxWindowForInterval[resolvedInterval]; ok && winDur > maxDur {
			winDur = maxDur
			resolvedWindow = nearestWindowLabel(winDur)
		}
	}

	rangeEnd = end
	rangeStart = rangeEnd.Add(-winDur)

	// Daily strips use inclusive calendar days (90d → 90 cells ending today).
	if resolvedInterval == models.StatusInterval1d {
		days := windowDayCount(resolvedWindow)
		dayEnd := time.Date(rangeEnd.Year(), rangeEnd.Month(), rangeEnd.Day(), 0, 0, 0, 0, time.UTC)
		rangeStart = dayEnd.Add(-time.Duration(days-1) * 24 * time.Hour)
		rangeEnd = dayEnd.Add(24 * time.Hour)
	}

	// Keep the requested display window (e.g. 90 empty day cells). Only prevent seeking
	// so far back that the whole window falls before retention.
	if retentionDays < 1 {
		retentionDays = 30
	}
	retentionStart := now.Add(-time.Duration(retentionDays) * 24 * time.Hour)
	if rangeEnd.Before(retentionStart) || (!rangeEnd.After(retentionStart) && rangeStart.Before(retentionStart)) {
		if rangeEnd.Before(retentionStart.Add(time.Hour)) {
			rangeEnd = now
			rangeStart = rangeEnd.Add(-winDur)
			if resolvedInterval == models.StatusInterval1d {
				days := windowDayCount(resolvedWindow)
				dayEnd := time.Date(rangeEnd.Year(), rangeEnd.Month(), rangeEnd.Day(), 0, 0, 0, 0, time.UTC)
				rangeStart = dayEnd.Add(-time.Duration(days-1) * 24 * time.Hour)
				rangeEnd = dayEnd.Add(24 * time.Hour)
			}
		}
	}
	if !rangeEnd.After(rangeStart) {
		rangeEnd = rangeStart.Add(time.Minute)
	}
	return resolvedInterval, resolvedWindow, rangeStart, rangeEnd, nil
}

func windowDayCount(w string) int {
	switch w {
	case models.StatusWindow7d:
		return 7
	case models.StatusWindow30d:
		return 30
	case models.StatusWindow90d:
		return 90
	case models.StatusWindow1h, models.StatusWindow3h, models.StatusWindow6h, models.StatusWindow12h, models.StatusWindow24h:
		return 1
	default:
		return 90
	}
}

func parseStatusWindow(w string) (time.Duration, error) {
	switch w {
	case models.StatusWindow1h:
		return time.Hour, nil
	case models.StatusWindow3h:
		return 3 * time.Hour, nil
	case models.StatusWindow6h:
		return 6 * time.Hour, nil
	case models.StatusWindow12h:
		return 12 * time.Hour, nil
	case models.StatusWindow24h:
		return 24 * time.Hour, nil
	case models.StatusWindow7d:
		return 7 * 24 * time.Hour, nil
	case models.StatusWindow30d:
		return 30 * 24 * time.Hour, nil
	case models.StatusWindow90d:
		return 90 * 24 * time.Hour, nil
	default:
		return 0, fmt.Errorf("invalid window %q", w)
	}
}

func nearestWindowLabel(d time.Duration) string {
	candidates := []struct {
		label string
		dur   time.Duration
	}{
		{models.StatusWindow1h, time.Hour},
		{models.StatusWindow3h, 3 * time.Hour},
		{models.StatusWindow6h, 6 * time.Hour},
		{models.StatusWindow12h, 12 * time.Hour},
		{models.StatusWindow24h, 24 * time.Hour},
		{models.StatusWindow7d, 7 * 24 * time.Hour},
		{models.StatusWindow30d, 30 * 24 * time.Hour},
		{models.StatusWindow90d, 90 * 24 * time.Hour},
	}
	best := candidates[0].label
	bestDiff := absDuration(d - candidates[0].dur)
	for _, c := range candidates[1:] {
		diff := absDuration(d - c.dur)
		if diff < bestDiff {
			best = c.label
			bestDiff = diff
		}
	}
	return best
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func normalizeStringList(in []string, allow map[string]struct{}, fallback []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if _, ok := allow[v]; !ok {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	if len(out) == 0 {
		return append([]string(nil), fallback...)
	}
	return out
}

func sortStatusTokens(in []string, order []string) []string {
	rank := make(map[string]int, len(order))
	for i, v := range order {
		rank[v] = i
	}
	out := append([]string(nil), in...)
	sort.SliceStable(out, func(i, j int) bool {
		ri, okI := rank[out[i]]
		rj, okJ := rank[out[j]]
		if !okI {
			ri = len(order)
		}
		if !okJ {
			rj = len(order)
		}
		if ri != rj {
			return ri < rj
		}
		return out[i] < out[j]
	})
	return out
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func slugifyGroup(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if unicode.IsSpace(r) {
			b.WriteByte('-')
		}
	}
	out := slugNonAlnum.ReplaceAllString(b.String(), "-")
	out = strings.Trim(out, "-")
	if len(out) > 48 {
		out = out[:48]
		out = strings.Trim(out, "-")
	}
	return out
}

func publicViewSettings(s models.StatusPageSettings) models.PublicStatusViewSettings {
	groups := s.Groups
	if groups == nil {
		groups = []models.StatusPageGroup{}
	}
	return models.PublicStatusViewSettings{
		RefreshIntervalSec: s.RefreshIntervalSec,
		DefaultInterval:    s.DefaultInterval,
		AllowedIntervals:   append([]string(nil), s.AllowedIntervals...),
		DefaultWindow:      s.DefaultWindow,
		AllowedWindows:     append([]string(nil), s.AllowedWindows...),
		Groups:             groups,
	}
}

func publicViewSettingsWithRetention(s models.StatusPageSettings, retentionDays int) models.PublicStatusViewSettings {
	out := publicViewSettings(s)
	if retentionDays < 1 {
		retentionDays = 30
	}
	out.RetentionDays = retentionDays
	return out
}

// NormalizeAgentHistorySettings fills refresh/interval/window fields on agent status page config.
func NormalizeAgentHistorySettings(cfg *models.AgentStatusPageConfig) error {
	if cfg == nil {
		return nil
	}
	normalized, err := NormalizeStatusPageSettings(models.StatusPageSettings{
		RefreshIntervalSec: cfg.RefreshIntervalSec,
		DefaultInterval:    cfg.DefaultInterval,
		AllowedIntervals:   cfg.AllowedIntervals,
		DefaultWindow:      cfg.DefaultWindow,
		AllowedWindows:     cfg.AllowedWindows,
		Groups:             nil,
	}, nil)
	if err != nil {
		return err
	}
	cfg.RefreshIntervalSec = normalized.RefreshIntervalSec
	cfg.DefaultInterval = normalized.DefaultInterval
	cfg.AllowedIntervals = normalized.AllowedIntervals
	cfg.DefaultWindow = normalized.DefaultWindow
	cfg.AllowedWindows = normalized.AllowedWindows
	return nil
}
