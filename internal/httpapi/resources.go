package httpapi

import (
	"englishlisten/sdwan/internal/app"
	"englishlisten/sdwan/internal/storage/sqlc"
	"errors"
	"net/http"
)

func (r *Router) resources(w http.ResponseWriter, req *http.Request) {
	ctx := req.Context()
	u, err := r.svc.AdminFromToken(ctx, req.Header.Get("Authorization"))
	if err != nil {
		writeError(w, 401, err)
		return
	}
	switch req.Method {
	case "POST":
		var body sqlc.Resource
		if err := readJSON(req, &body); err != nil {
			writeError(w, 400, err)
			return
		}
		if err := r.svc.CreateResource(ctx, u, body); err != nil {
			writeError(w, 400, err)
			return
		}
	case "DELETE":
		if err := r.svc.DeleteResource(ctx, u, req.PathValue("id")); err != nil {
			writeError(w, 500, err)
			return
		}
	}
	items, err := r.svc.Resources(ctx, u.ID)
	if err != nil {
		writeError(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"resources": items})
}
func (r *Router) deviceResources(w http.ResponseWriter, req *http.Request) {
	items, err := r.svc.DeviceResources(req.Context(), req.Header.Get("Authorization"))
	if err != nil {
		status := 500
		if errors.Is(err, app.ErrUnauthorized) {
			status = 401
		}
		writeError(w, status, err)
		return
	}
	writeJSON(w, 200, map[string]any{"resources": items})
}
