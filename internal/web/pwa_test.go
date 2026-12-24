package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPWAAssetsAreServed(t *testing.T) {
	for _, tc := range []struct{ path, contentType string }{
		{"/manifest.webmanifest", "application/manifest+json"},
		{"/service-worker.js", "application/javascript"},
		{"/pwa/icon.svg", "image/svg+xml"},
	} {
		rr := httptest.NewRecorder()
		PWAAsset(rr, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("%s status=%d", tc.path, rr.Code)
		}
		if !strings.Contains(rr.Header().Get("Content-Type"), tc.contentType) {
			t.Fatalf("%s content-type=%q", tc.path, rr.Header().Get("Content-Type"))
		}
	}
}

func TestServiceWorkerDoesNotCacheApplicationRequests(t *testing.T) {
	data, err := pwaAssets.ReadFile("pwa/service-worker.js")
	if err != nil {
		t.Fatal(err)
	}
	source := string(data)
	if strings.Contains(source, "event.respondWith") && !strings.Contains(source, "!STATIC_ASSETS.includes(url.pathname)") {
		t.Fatal("service worker fetch handler must be limited to explicit static asset allowlist")
	}
	for _, forbidden := range []string{"/api/", "/login", "/requests"} {
		if strings.Contains(source, "\"" + forbidden) {
			t.Fatalf("service worker must not cache %s", forbidden)
		}
	}
}

func TestRenderInjectsPWAAndMobileMetadata(t *testing.T) {
	rr := httptest.NewRecorder()
	Render(rr, "login.html", map[string]any{"CompanyName": "Test", "CSRF": "token"})
	body := rr.Body.String()
	for _, expected := range []string{
		`rel="manifest"`,
		`name="viewport"`,
		`register('/service-worker.js')`,
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("rendered page missing %q", expected)
		}
	}
}
