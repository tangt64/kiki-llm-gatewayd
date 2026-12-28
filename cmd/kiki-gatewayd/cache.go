package main

import (
	"encoding/json"
	"errors"
	"net/http"

	"kiki-llm-gatewayd/internal/control"
	"kiki-llm-gatewayd/internal/modelcache"
)

func cacheError(w http.ResponseWriter, err error) {
	status := 500
	switch {
	case errors.Is(err, modelcache.ErrInvalid):
		status = 400
	case errors.Is(err, modelcache.ErrNotFound):
		status = 404
	case errors.Is(err, modelcache.ErrBusy), errors.Is(err, modelcache.ErrConflict):
		status = 409
	case errors.Is(err, modelcache.ErrIntegrity):
		status = 422
	case errors.Is(err, modelcache.ErrCapacity):
		status = 507
	case errors.Is(err, modelcache.ErrAuth):
		status = 403
	case errors.Is(err, modelcache.ErrInterrupted):
		status = 502
	}
	control.JSON(w, status, map[string]string{"error": err.Error()})
}

func registerCache(mux *http.ServeMux, cache *modelcache.Cache, token string) {
	admin := func(handler http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !control.Authorized(r, token) {
				http.Error(w, "unauthorized", 401)
				return
			}
			handler(w, r)
		}
	}
	mux.HandleFunc("GET /internal/cache", admin(func(w http.ResponseWriter, r *http.Request) {
		control.JSON(w, 200, cache.Snapshot())
	}))
	mux.HandleFunc("POST /internal/cache", admin(func(w http.ResponseWriter, r *http.Request) {
		var req modelcache.DownloadRequest
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req) != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		entry, err := cache.Download(r.Context(), req)
		if err != nil {
			cacheError(w, err)
			return
		}
		control.JSON(w, 200, entry)
	}))
	mux.HandleFunc("POST /internal/cache/{file}/verify", admin(func(w http.ResponseWriter, r *http.Request) {
		_, release, err := cache.Acquire(r.Context(), r.PathValue("file"))
		if err != nil {
			cacheError(w, err)
			return
		}
		defer release()
		control.JSON(w, 200, map[string]string{"status": "verified"})
	}))
	mux.HandleFunc("DELETE /internal/cache/{file}", admin(func(w http.ResponseWriter, r *http.Request) {
		if err := cache.Delete(r.PathValue("file")); err != nil {
			cacheError(w, err)
			return
		}
		w.WriteHeader(204)
	}))
	mux.HandleFunc("POST /internal/cache/prune", admin(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			TargetBytes *int64 `json:"target_bytes"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req) != nil || req.TargetBytes == nil {
			http.Error(w, "invalid target", 400)
			return
		}
		if err := cache.Prune(*req.TargetBytes); err != nil {
			cacheError(w, err)
			return
		}
		control.JSON(w, 200, cache.Snapshot())
	}))
}
