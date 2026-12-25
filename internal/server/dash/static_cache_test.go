package dash

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/go-sphere/httpx/stdx"
)

func TestCacheStatic(t *testing.T) {
	engine := stdx.New()
	engine.Group("/dash", cacheStatic).StaticFS("/", fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html>")},
		"assets/index-1a2b.js": {Data: []byte("export {}")},
	})

	tests := []struct {
		path      string
		status    int
		cacheable string
	}{
		{"/dash/", http.StatusOK, "no-cache"},
		{"/dash/assets/index-1a2b.js", http.StatusOK, "public, max-age=31536000, immutable"},
		// A page of an older version asks for files that are gone. Caching that
		// answer would outlive a rollback to the version that has them.
		{"/dash/assets/gone.js", http.StatusNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			engine.(http.Handler).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d", rec.Code, tt.status)
			}
			if got := rec.Header().Get("Cache-Control"); got != tt.cacheable {
				t.Errorf("Cache-Control = %q, want %q", got, tt.cacheable)
			}
		})
	}
}
