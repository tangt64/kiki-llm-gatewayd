package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"kiki-llm-gatewayd/internal/chatstore"
	"kiki-llm-gatewayd/internal/control"
)

func registerChat(mux *http.ServeMux, token string, store *chatstore.Store) {
	admin := func(handler http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if !control.Authorized(r, token) {
				http.Error(w, "unauthorized", 401)
				return
			}
			handler(w, r)
		}
	}
	result := func(w http.ResponseWriter, value any, err error) {
		if err == nil {
			control.JSON(w, 200, value)
			return
		}
		code := 500
		message := "chat storage error"
		switch {
		case errors.Is(err, chatstore.ErrInvalid):
			code, message = 400, err.Error()
		case errors.Is(err, chatstore.ErrMissing):
			code, message = 404, err.Error()
		case errors.Is(err, chatstore.ErrConflict):
			code, message = 409, err.Error()
		case errors.Is(err, chatstore.ErrCapacity):
			code, message = 507, err.Error()
		}
		control.JSON(w, code, map[string]string{"error": message})
	}
	decode := func(w http.ResponseWriter, r *http.Request, value any) bool {
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(value) != nil {
			result(w, nil, chatstore.ErrInvalid)
			return false
		}
		return true
	}
	mux.HandleFunc("GET /internal/chat/sessions", admin(func(w http.ResponseWriter, r *http.Request) {
		value, err := store.List()
		result(w, value, err)
	}))
	mux.HandleFunc("POST /internal/chat/sessions", admin(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Title string
			Model string
			File  string
		}
		if !decode(w, r, &req) {
			return
		}
		value, err := store.Create(req.Title, req.Model, req.File)
		result(w, value, err)
	}))
	mux.HandleFunc("GET /internal/chat/sessions/{id}", admin(func(w http.ResponseWriter, r *http.Request) {
		value, err := store.Get(r.PathValue("id"))
		result(w, value, err)
	}))
	mux.HandleFunc("POST /internal/chat/sessions/{id}/turns", admin(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Revision int
			Turn     chatstore.Turn
		}
		if !decode(w, r, &req) {
			return
		}
		value, err := store.Append(r.PathValue("id"), req.Revision, req.Turn)
		result(w, value, err)
	}))
	mux.HandleFunc("PATCH /internal/chat/sessions/{id}", admin(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Revision int
			Title    string
		}
		if !decode(w, r, &req) {
			return
		}
		value, err := store.Rename(r.PathValue("id"), req.Revision, req.Title)
		result(w, value, err)
	}))
	mux.HandleFunc("DELETE /internal/chat/sessions/{id}", admin(func(w http.ResponseWriter, r *http.Request) {
		revision, err := strconv.Atoi(r.URL.Query().Get("revision"))
		if err != nil {
			result(w, nil, chatstore.ErrInvalid)
			return
		}
		if err = store.Delete(r.PathValue("id"), revision); err != nil {
			result(w, nil, err)
			return
		}
		w.WriteHeader(204)
	}))
}
