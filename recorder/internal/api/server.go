package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"wrir-recorder/internal/storage"

	"github.com/go-chi/chi/v5"
)

type Server struct {
	store *storage.FS
}

func NewServer(store *storage.FS) *Server {
	return &Server{store: store}
}

func (s *Server) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/api/v1/shows", s.listShows)
	r.Get("/api/v1/shows/{datestamp}", s.getShow)
	r.Get("/api/v1/audio/shows/{datestamp}", s.streamShow)
	r.Get("/api/v1/live/artists", s.liveArtists)
	r.Get("/api/v1/live/genres", s.liveGenres)
	r.Get("/api/v1/live/tracks", s.liveTracks)
	r.Get("/api/v1/audio/live/{id}", s.streamLive)
	// r.Get("/status", s.status)

	fs := http.FileServer(http.Dir("./static"))
	r.Handle("/*", fs)
	return r
}

func (s *Server) listShows(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	shows := s.store.ListShows(q.Get("type"))

	if ds := q.Get("date"); ds != "" {
		filtered := make([]storage.ShowMeta, 0)
		for _, sh := range shows {
			if strings.HasPrefix(sh.Datestamp, ds) {
				filtered = append(filtered, sh)
			}
		}
		shows = filtered
	}
	respond(w, shows)
}

func (s *Server) getShow(w http.ResponseWriter, r *http.Request) {
	ds := chi.URLParam(r, "datestamp")
	sh := s.store.GetShow(ds)
	if sh == nil {
		http.NotFound(w, r)
		return
	}
	respond(w, sh)
}

func (s *Server) streamShow(w http.ResponseWriter, r *http.Request) {
	ds := chi.URLParam(r, "datestamp")
	sh := s.store.GetShow(ds)
	if sh == nil || sh.FilePath == "" {
		http.NotFound(w, r)
		return
	}
	serveFile(w, r, sh.FilePath)
}

func (s *Server) liveArtists(w http.ResponseWriter, r *http.Request) {
	respond(w, s.store.LiveArtists())
}

func (s *Server) liveGenres(w http.ResponseWriter, r *http.Request) {
	respond(w, s.store.LiveGenres())
}

func (s *Server) liveTracks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	tracks := s.store.LiveTracks(q.Get("artist"), q.Get("genre"), q.Get("show"))
	respond(w, tracks)
}

func (s *Server) streamLive(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	tr := s.store.GetLiveTrack(id)
	if tr == nil || tr.FilePath == "" {
		http.NotFound(w, r)
		return
	}
	serveFile(w, r, tr.FilePath)
}

func respond(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	_ = json.NewEncoder(w).Encode(v)
}

func serveFile(w http.ResponseWriter, r *http.Request, path string) {
	f, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, _ := f.Stat()
	http.ServeContent(w, r, filepath.Base(path), st.ModTime(), f)
}
