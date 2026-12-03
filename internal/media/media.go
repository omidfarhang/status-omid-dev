package media

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const MaxUploadBytes = 2 << 20 // 2 MiB

var allowedTypes = map[string]string{
	"image/png":                ".png",
	"image/jpeg":               ".jpg",
	"image/webp":               ".webp",
	"image/gif":                ".gif",
	"image/svg+xml":            ".svg",
	"image/x-icon":             ".ico",
	"image/vnd.microsoft.icon": ".ico",
}

// Store persists uploaded brand/media assets under DataDir/media.
type Store struct {
	Dir string
}

// New returns a media store rooted at dataDir/media.
func New(dataDir string) (*Store, error) {
	dir := filepath.Join(strings.TrimRight(dataDir, string(filepath.Separator)), "media")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create media dir: %w", err)
	}
	return &Store{Dir: dir}, nil
}

// Save validates and writes an uploaded image, returning a public /media/... URL path.
func (s *Store) Save(r io.Reader, declaredType, filename string) (string, error) {
	if s == nil || s.Dir == "" {
		return "", fmt.Errorf("media store not configured")
	}
	limited := io.LimitReader(r, MaxUploadBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return "", fmt.Errorf("read upload: %w", err)
	}
	if len(data) == 0 {
		return "", fmt.Errorf("empty file")
	}
	if len(data) > MaxUploadBytes {
		return "", fmt.Errorf("file too large (max %d bytes)", MaxUploadBytes)
	}

	ct := strings.TrimSpace(strings.ToLower(declaredType))
	if ct == "" {
		ct = http.DetectContentType(data)
	}
	if i := strings.Index(ct, ";"); i >= 0 {
		ct = strings.TrimSpace(ct[:i])
	}
	ext, ok := allowedTypes[ct]
	if !ok {
		sniffed := http.DetectContentType(data)
		if i := strings.Index(sniffed, ";"); i >= 0 {
			sniffed = strings.TrimSpace(sniffed[:i])
		}
		ext, ok = allowedTypes[sniffed]
		ct = sniffed
		if !ok {
			if e := strings.ToLower(filepath.Ext(filename)); e == ".ico" {
				ext = ".ico"
				ok = true
			}
		}
	}
	if !ok {
		return "", fmt.Errorf("unsupported content type %q", ct)
	}

	id, err := randomID()
	if err != nil {
		return "", err
	}
	name := id + ext
	path := filepath.Join(s.Dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", fmt.Errorf("write media: %w", err)
	}
	return "/media/" + name, nil
}

// Open opens a media file by basename (no path separators).
func (s *Store) Open(name string) (*os.File, string, error) {
	if s == nil || s.Dir == "" {
		return nil, "", fmt.Errorf("media store not configured")
	}
	base := filepath.Base(name)
	if base != name || base == "." || base == ".." {
		return nil, "", fmt.Errorf("invalid media name")
	}
	path := filepath.Join(s.Dir, base)
	f, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	ct := mime.TypeByExtension(filepath.Ext(base))
	if ct == "" {
		ct = "application/octet-stream"
	}
	return f, ct, nil
}

// Handler serves GET /media/{name} from the store.
func (s *Store) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/media/")
		name = strings.Trim(name, "/")
		f, ct, err := s.Open(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		mod := time.Time{}
		if err == nil {
			mod = info.ModTime()
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "public, max-age=86400")
		http.ServeContent(w, r, name, mod, f)
	})
}

func randomID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("random id: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}
