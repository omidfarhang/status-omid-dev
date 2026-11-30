package logutil_test

import (
	"strings"
	"testing"

	"github.com/omidfarhang/status-omid-dev/internal/logutil"
)

func TestScrubBearerAndPassword(t *testing.T) {
	in := `Authorization: Bearer abc.def-ghi password=s3cret token=xyz`
	out := logutil.Scrub(in)
	if strings.Contains(out, "abc.def") || strings.Contains(out, "s3cret") || strings.Contains(out, "xyz") {
		t.Fatalf("secrets leaked: %q", out)
	}
	if !strings.Contains(out, "Bearer ***") || !strings.Contains(out, "password=***") {
		t.Fatalf("unexpected scrub: %q", out)
	}
}

func TestScrubJSON(t *testing.T) {
	in := `{"password":"hunter2","token":"t0k"}`
	out := logutil.Scrub(in)
	if strings.Contains(out, "hunter2") || strings.Contains(out, "t0k") {
		t.Fatalf("json secrets leaked: %q", out)
	}
}

func TestScrubCookie(t *testing.T) {
	in := "Cookie: status_session=deadbeef; other=1"
	out := logutil.Scrub(in)
	if strings.Contains(out, "deadbeef") {
		t.Fatalf("cookie leaked: %q", out)
	}
}
