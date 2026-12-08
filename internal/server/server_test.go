package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStaticAndStateEndpoints(t *testing.T) {
	srv := New("v1.2.3")
	h := srv.Handler()

	paths := []string{"/", "/app.css", "/i18n.js", "/app.js"}
	for _, p := range paths {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: got status %d, want 200", p, rec.Code)
		}
		if rec.Body.Len() == 0 {
			t.Fatalf("GET %s: empty body", p)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/state: got status %d, want 200", rec.Code)
	}

	var st FullState
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("decode /api/state: %v", err)
	}
	if st.AppVersion != "v1.2.3" {
		t.Fatalf("appVersion = %q, want %q", st.AppVersion, "v1.2.3")
	}
}
