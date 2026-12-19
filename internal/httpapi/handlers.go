package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/luizmrd/terraria-server/internal/terraria"
)

type Handlers struct {
	mgr  *terraria.Manager
	auth *Auth
}

func NewHandlers(mgr *terraria.Manager, auth *Auth) *Handlers {
	return &Handlers{mgr: mgr, auth: auth}
}

func (h *Handlers) Health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handlers) AuthStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{
		"auth_required": h.auth.Enabled(),
		"authenticated": h.auth.IsAuthenticated(r),
	})
}

func (h *Handlers) Login(w http.ResponseWriter, r *http.Request) {
	if !h.auth.Enabled() {
		writeJSON(w, http.StatusOK, map[string]bool{"authenticated": true})
		return
	}

	var body struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON inválido"})
		return
	}

	if !h.auth.VerifyPassword(body.Password) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "senha incorreta"})
		return
	}

	h.auth.SetSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]bool{"authenticated": true})
}

func (h *Handlers) Logout(w http.ResponseWriter, r *http.Request) {
	h.auth.ClearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]bool{"authenticated": false})
}

func (h *Handlers) Status(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.mgr.Status())
}

func (h *Handlers) Logs(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"logs": h.mgr.Logs(),
	})
}

func (h *Handlers) StartServer(w http.ResponseWriter, _ *http.Request) {
	err := h.mgr.Start()
	if err != nil {
		if errors.Is(err, terraria.ErrAlreadyRunning) {
			writeJSON(w, http.StatusOK, map[string]any{
				"message": err.Error(),
				"status":  h.mgr.Status(),
			})
			return
		}
		if errors.Is(err, terraria.ErrIsStopping) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"message": "Servidor iniciando...",
		"status":  h.mgr.Status(),
	})
}

func (h *Handlers) StopServer(w http.ResponseWriter, _ *http.Request) {
	st := h.mgr.Status()
	if st.State == terraria.StateStopped {
		writeJSON(w, http.StatusOK, map[string]any{
			"message": terraria.ErrAlreadyStopped.Error(),
			"status":  st,
		})
		return
	}

	if st.State != terraria.StateStopping {
		go func() {
			_ = h.mgr.Stop("Parada solicitada pelo painel")
		}()
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"message": "Salvando mundo e desligando o servidor...",
		"status":  h.mgr.Status(),
	})
}

func (h *Handlers) Events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming não suportado", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch := h.mgr.Subscribe()
	defer h.mgr.Unsubscribe(ch)

	send := func(ev terraria.StreamEvent) bool {
		payload, err := json.Marshal(ev)
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", payload); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	initialStatus := h.mgr.Status()
	if !send(terraria.StreamEvent{Type: "status", Status: &initialStatus}) {
		return
	}
	for _, entry := range h.mgr.Logs() {
		entryCopy := entry
		if !send(terraria.StreamEvent{Type: "log", Log: &entryCopy}) {
			return
		}
	}

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case ev, open := <-ch:
			if !open {
				return
			}
			if !send(ev) {
				return
			}
		case <-ticker.C:
			st := h.mgr.Status()
			if !send(terraria.StreamEvent{Type: "status", Status: &st}) {
				return
			}
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
