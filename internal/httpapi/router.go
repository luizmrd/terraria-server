package httpapi

import (
	"io/fs"
	"net/http"

	"github.com/luizmrd/terraria-server/internal/terraria"
	"github.com/luizmrd/terraria-server/internal/web"
)

func NewRouter(mgr *terraria.Manager, panelPassword string) http.Handler {
	auth := NewAuth(panelPassword)
	h := NewHandlers(mgr, auth)

	mux := http.NewServeMux()

	// Public endpoints
	mux.HandleFunc("GET /api/health", h.Health)
	mux.HandleFunc("GET /api/auth", h.AuthStatus)
	mux.HandleFunc("POST /api/login", h.Login)
	mux.HandleFunc("POST /api/logout", h.Logout)

	// Protected API endpoints
	mux.HandleFunc("GET /api/status", auth.RequireAuth(h.Status))
	mux.HandleFunc("GET /api/logs", auth.RequireAuth(h.Logs))
	mux.HandleFunc("POST /api/start", auth.RequireAuth(h.StartServer))
	mux.HandleFunc("POST /api/stop", auth.RequireAuth(h.StopServer))
	mux.HandleFunc("GET /api/events", auth.RequireAuth(h.Events))

	// Static web control panel
	staticFS, err := fs.Sub(web.StaticFiles, "static")
	if err != nil {
		panic(err)
	}
	mux.Handle("/", http.FileServer(http.FS(staticFS)))

	return mux
}
