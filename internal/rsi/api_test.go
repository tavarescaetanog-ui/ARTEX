package rsi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
)

func itoa(id int64) string { return strconv.FormatInt(id, 10) }

func newMux(t *testing.T, withAuth bool) (*http.ServeMux, *Store) {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "api.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	h := &Handler{Store: s}
	if withAuth {
		h.Auth = func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer ok" {
					writeErr(w, http.StatusUnauthorized, "rsi.error.auth")
					return
				}
				next.ServeHTTP(w, r)
			})
		}
	}
	mux := http.NewServeMux()
	h.Register(mux)
	return mux, s
}

func TestAuthObrigatoria(t *testing.T) {
	mux, _ := newMux(t, true)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		path := "/api/skill-gaps"
		if method == http.MethodPost {
			path = "/api/skill-gaps/1/approve"
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s = %d, quer 401", method, path, rec.Code)
		}
	}
}

func TestFluxoListApproveReject(t *testing.T) {
	mux, s := newMux(t, false)
	id, err := s.Insert(t.Context(), sampleLesson())
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/skill-gaps", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list = %d", rec.Code)
	}
	var body gapResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Pending) != 1 || len(body.Gaps) != 1 {
		t.Fatalf("corpo inesperado: %+v", body)
	}
	if body.Pending[0].SkillSlug != "web-content-enum" {
		t.Fatalf("lição inesperada: %+v", body.Pending[0])
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost,
		"/api/skill-gaps/"+itoa(id)+"/approve", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("approve = %d: %s", rec.Code, rec.Body.String())
	}
	// revisar de novo -> 404
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost,
		"/api/skill-gaps/"+itoa(id)+"/reject", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("reject repetido = %d, quer 404", rec.Code)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/skill-gaps/abc/reject", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("id inválido = %d, quer 400", rec.Code)
	}
	pending, _ := s.ListPending(t.Context(), 10)
	if len(pending) != 0 {
		t.Fatalf("ainda pendente: %+v", pending)
	}
}
