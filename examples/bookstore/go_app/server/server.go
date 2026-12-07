// Package server exposes the Go net/http JSON API for the bookstore catalog.
package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/examples/bookstore/go_app/service"
)

// Server serves HTTP JSON endpoints backed by service.Service.
type Server struct {
	svc *service.Service
	mux *http.ServeMux
}

// New constructs a Server and registers all API routes.
func New(svc *service.Service) *Server {
	s := &Server{
		svc: svc,
		mux: http.NewServeMux(),
	}
	s.mux.HandleFunc("GET /api/books", s.handleListBooks)
	s.mux.HandleFunc("POST /api/books", s.handleCreateBook)
	s.mux.HandleFunc("GET /api/authors/{id}/summary", s.handleAuthorSummary)
	s.mux.HandleFunc("POST /api/books/{id}/reviews", s.handleAddReview)
	s.mux.HandleFunc("GET /api/stats", s.handleStats)
	return s
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) handleListBooks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var filter service.ListBooksFilter
	filter.Status = strings.TrimSpace(q.Get("status"))
	filter.TagSlug = strings.TrimSpace(q.Get("tag"))
	filter.Search = strings.TrimSpace(q.Get("search"))

	if rawAuthor := strings.TrimSpace(q.Get("author_id")); rawAuthor != "" {
		id, err := strconv.ParseInt(rawAuthor, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid author_id")
			return
		}
		filter.AuthorID = id
	}
	if rawMin := strings.TrimSpace(q.Get("min_price")); rawMin != "" {
		d, err := types.ParseDecimal(rawMin)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid min_price")
			return
		}
		filter.MinPrice = &d
	}
	if rawMax := strings.TrimSpace(q.Get("max_price")); rawMax != "" {
		d, err := types.ParseDecimal(rawMax)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid max_price")
			return
		}
		filter.MaxPrice = &d
	}

	books, err := s.svc.ListBooks(r.Context(), filter)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"books": books})
}

func (s *Server) handleCreateBook(w http.ResponseWriter, r *http.Request) {
	var in service.CreateBookInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	book, err := s.svc.CreateBook(r.Context(), in)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, book)
}

func (s *Server) handleAuthorSummary(w http.ResponseWriter, r *http.Request) {
	authorID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || authorID <= 0 {
		writeError(w, http.StatusBadRequest, "invalid author id")
		return
	}
	summary, err := s.svc.GetAuthorSummary(r.Context(), authorID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) handleAddReview(w http.ResponseWriter, r *http.Request) {
	bookID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || bookID <= 0 {
		writeError(w, http.StatusBadRequest, "invalid book id")
		return
	}
	var in service.CreateReviewInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	rev, err := s.svc.AddReview(r.Context(), bookID, in)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rev)
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.svc.GetStats(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, service.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrConflict):
		writeError(w, http.StatusConflict, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
