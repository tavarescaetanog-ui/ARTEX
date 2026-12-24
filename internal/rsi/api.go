package rsi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/internal/i18n"
)

// Handler expõe /api/skill-gaps. auth é o middleware de operador já existente.
type Handler struct {
	Store *Store
	Auth  func(http.Handler) http.Handler
}

// Register monta as rotas.
func (h *Handler) Register(mux *http.ServeMux) {
	wrap := func(fn http.HandlerFunc) http.Handler {
		if h.Auth != nil {
			return h.Auth(fn)
		}
		return fn
	}
	mux.Handle("GET /api/skill-gaps", wrap(h.list))
	mux.Handle("POST /api/skill-gaps/{id}/approve", wrap(h.approve))
	mux.Handle("POST /api/skill-gaps/{id}/reject", wrap(h.reject))
}

type gapResponse struct {
	Gaps    []Gap    `json:"gaps"`
	Pending []Lesson `json:"pending_lessons"`
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	gaps, err := h.Store.ListGaps(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "rsi.error.list")
		return
	}
	pending, err := h.Store.ListPending(ctx, 100)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "rsi.error.list")
		return
	}
	if gaps == nil {
		gaps = []Gap{}
	}
	if pending == nil {
		pending = []Lesson{}
	}
	writeJSON(w, http.StatusOK, gapResponse{Gaps: gaps, Pending: pending})
}

func (h *Handler) approve(w http.ResponseWriter, r *http.Request) {
	h.decide(w, r, StatusApproved)
}

func (h *Handler) reject(w http.ResponseWriter, r *http.Request) {
	h.decide(w, r, StatusRejected)
}

func (h *Handler) decide(w http.ResponseWriter, r *http.Request, status string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "rsi.error.bad_id")
		return
	}
	reviewer := strings.TrimSpace(r.Header.Get("X-Operator"))
	if reviewer == "" {
		reviewer = "operator"
	}
	switch err := h.Store.SetStatus(r.Context(), id, status, reviewer); {
	case errors.Is(err, ErrNotFound):
		writeErr(w, http.StatusNotFound, "rsi.error.not_found")
		return
	case err != nil:
		writeErr(w, http.StatusInternalServerError, "rsi.error.decide")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": status})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// writeErr responde com a chave de i18n e a mensagem traduzida.
func writeErr(w http.ResponseWriter, code int, key string) {
	writeJSON(w, code, map[string]string{"error": key, "message": i18n.T(key)})
}
