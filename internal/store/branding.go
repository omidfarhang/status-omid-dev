package store

import (
	"context"
	"database/sql"
	"strings"

	"github.com/omidfarhang/status-omid-dev/internal/models"
)

// InstanceBranding is the admin-configured brand shown in the main panel and
// inherited by agent status pages when their branding fields are blank.
type InstanceBranding struct {
	BrandName  string
	LogoURL    string
	FaviconURL string
	PublicURL  string
}

// GetInstanceBranding loads brand_name / logo_url / favicon_url / public_url from settings.
func (s *Store) GetInstanceBranding(ctx context.Context) InstanceBranding {
	out := InstanceBranding{}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT key, value FROM settings
		WHERE key IN ('brand_name', 'logo_url', 'favicon_url', 'public_url')
	`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			continue
		}
		v = strings.TrimSpace(v)
		switch k {
		case "brand_name":
			out.BrandName = v
		case "logo_url":
			out.LogoURL = v
		case "favicon_url":
			out.FaviconURL = v
		case "public_url":
			out.PublicURL = v
		}
	}
	return out
}

// GetSetting returns a single settings value or empty string.
func (s *Store) GetSetting(ctx context.Context, key string) string {
	var v string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if err == sql.ErrNoRows || err != nil {
		return ""
	}
	return strings.TrimSpace(v)
}

// ResolveAgentStatusPageBranding fills blank brand fields from instance settings and
// rewrites relative /media/... URLs to absolute URLs using public_url.
func (s *Store) ResolveAgentStatusPageBranding(ctx context.Context, cfg models.AgentStatusPageConfig) models.AgentStatusPageConfig {
	brand := s.GetInstanceBranding(ctx)
	if strings.TrimSpace(cfg.BrandName) == "" {
		cfg.BrandName = brand.BrandName
	}
	if strings.TrimSpace(cfg.LogoURL) == "" {
		cfg.LogoURL = brand.LogoURL
	}
	if strings.TrimSpace(cfg.FaviconURL) == "" {
		cfg.FaviconURL = brand.FaviconURL
	}
	base := brand.PublicURL
	if base == "" {
		base = strings.TrimSpace(s.PublicURL)
	}
	cfg.LogoURL = absolutizeMediaURL(base, cfg.LogoURL)
	cfg.FaviconURL = absolutizeMediaURL(base, cfg.FaviconURL)
	return cfg
}

func absolutizeMediaURL(publicURL, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	if !strings.HasPrefix(raw, "/") {
		return raw
	}
	base := strings.TrimRight(strings.TrimSpace(publicURL), "/")
	if base == "" {
		return raw
	}
	return base + raw
}
