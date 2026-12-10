package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/status"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

const (
	defaultEvery       = 20
	minEvery           = 2
	defaultKeep        = 5 * time.Second
	defaultReadTimeout = 120 * time.Second
)

// Reader reads a single factory folder into format 1 status Data.
type Reader func(ctx context.Context, folder string) (*status.Data, error)

// Config configures a view Server.
type Config struct {
	Folders     []string
	Every       int                                  // <= 0: default 20; clamped >= 2
	Keep        time.Duration                        // < 0: default 5s; 0: disables cache; > 0: cache TTL
	ReadTimeout time.Duration                        // <= 0: default 120s
	Now         func() time.Time                     // nil: time.Now
	After       func(time.Duration) <-chan time.Time // nil: time.After
	Zone        *time.Location                       // nil: view.MachineZone()
	Home        string                               // for ~ shortening
	Read        Reader                               // nil: status.Read in-process with DefaultOptions()
}

// DefaultConfig returns Config initialized with default intervals and timeouts.
func DefaultConfig() Config {
	return Config{
		Every:       defaultEvery,
		Keep:        defaultKeep,
		ReadTimeout: defaultReadTimeout,
	}
}

// Server serves / and /status.json for one or more factory folders.
type Server struct {
	folders     []string
	every       int
	keep        time.Duration
	readTimeout time.Duration
	now         func() time.Time
	after       func(time.Duration) <-chan time.Time
	zone        *time.Location
	home        string
	read        Reader

	mu      sync.Mutex
	hasRead bool
	readAt  time.Time
	entries []Entry
	clock   string
}

// New constructs a Server from cfg, applying defaults for unset fields.
func New(cfg Config) *Server {
	every := cfg.Every
	if every <= 0 {
		every = defaultEvery
	} else if every < minEvery {
		every = minEvery
	}
	keep := cfg.Keep
	if keep < 0 {
		keep = defaultKeep
	}
	readTimeout := cfg.ReadTimeout
	if readTimeout <= 0 {
		readTimeout = defaultReadTimeout
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	afterFn := cfg.After
	if afterFn == nil {
		afterFn = time.After
	}
	zone := cfg.Zone
	if zone == nil {
		zone = view.MachineZone()
	}
	reader := cfg.Read
	if reader == nil {
		reader = func(ctx context.Context, folder string) (*status.Data, error) {
			opts := status.DefaultOptions()
			opts.Now = nowFn
			opts.After = afterFn
			opts.Zone = zone
			opts.WithTelemetry = false
			res, err := status.Read(ctx, folder, opts)
			if err != nil {
				return nil, err
			}
			return res.Data, nil
		}
	}
	folders := append([]string(nil), cfg.Folders...)
	return &Server{
		folders:     folders,
		every:       every,
		keep:        keep,
		readTimeout: readTimeout,
		now:         nowFn,
		after:       afterFn,
		zone:        zone,
		home:        cfg.Home,
		read:        reader,
	}
}

func (s *Server) reading(ctx context.Context) ([]Entry, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if !s.hasRead || s.keep == 0 || now.Sub(s.readAt) > s.keep {
		entries := make([]Entry, 0, len(s.folders))
		for _, folder := range s.folders {
			if ctx.Err() != nil {
				entries = append(entries, Entry{
					Folder: folder,
					Error:  "factory status was stopped while reading it.",
				})
				continue
			}
			entries = append(entries, s.readOne(ctx, folder))
		}
		readAt := s.now()
		clock := readAt.In(s.zone).Format("15:04:05")
		if ctx.Err() != nil {
			// Do not poison the shared cache with a cancelled client request.
			return entries, clock
		}
		s.entries = entries
		s.readAt = readAt
		s.clock = clock
		s.hasRead = true
	}
	return s.entries, s.clock
}

func (s *Server) readOne(ctx context.Context, folder string) Entry {
	type outcome struct {
		data *status.Data
		err  error
	}
	rctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ch := make(chan outcome, 1)
	go func() {
		d, err := s.read(rctx, folder)
		ch <- outcome{data: d, err: err}
	}()
	select {
	case <-ctx.Done():
		cancel()
		return Entry{Folder: folder, Error: "factory status was stopped while reading it."}
	case <-s.after(s.readTimeout):
		cancel()
		secs := int(s.readTimeout / time.Second)
		if secs < 1 {
			secs = 1
		}
		return Entry{
			Folder: folder,
			Error:  fmt.Sprintf("factory status took more than %d seconds to read it.", secs),
		}
	case out := <-ch:
		if out.err != nil {
			msg := out.err.Error()
			if runes := []rune(msg); len(runes) > 300 {
				msg = string(runes[:300])
			}
			return Entry{Folder: folder, Error: "factory status could not read it: " + msg}
		}
		if out.data == nil || out.data.Format != 1 {
			return Entry{Folder: folder, Error: "factory status returned data in a form that this page does not know."}
		}
		return Entry{Folder: folder, Data: out.data}
	}
}

// Handler returns an http.Handler enforcing Host, method, route, and security
// headers. It must be assigned directly to http.Server.Handler (never wrapped
// in http.ServeMux).
func (s *Server) Handler(allowedHosts []string) http.Handler {
	allowed := make(map[string]bool, len(allowedHosts))
	for _, h := range allowedHosts {
		allowed[h] = true
	}
	firstHost := "127.0.0.1"
	if len(allowedHosts) > 0 {
		firstHost = allowedHosts[0]
	}

	writeAnswer := func(w http.ResponseWriter, r *http.Request, code int, contentType string, body []byte) {
		h := w.Header()
		h.Set("Server", "factory-view")
		h.Set("Content-Type", contentType)
		h.Set("Content-Length", strconv.Itoa(len(body)))
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", CSP())
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		w.WriteHeader(code)
		if r.Method != http.MethodHead {
			_, _ = w.Write(body)
		}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowed[r.Host] {
			writeAnswer(w, r, http.StatusForbidden, "text/plain; charset=utf-8",
				[]byte(fmt.Sprintf("This view answers at %s alone.\n", firstHost)))
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeAnswer(w, r, http.StatusMethodNotAllowed, "text/plain; charset=utf-8",
				[]byte("This view answers GET alone: it changes nothing.\n"))
			return
		}
		switch r.URL.Path {
		case "/":
			entries, clock := s.reading(r.Context())
			body := []byte(Page(entries, clock, s.every, s.home))
			writeAnswer(w, r, http.StatusOK, "text/html; charset=utf-8", body)
		case "/status.json":
			entries, _ := s.reading(r.Context())
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetEscapeHTML(false)
			enc.SetIndent("", "  ")
			_ = enc.Encode(entries)
			writeAnswer(w, r, http.StatusOK, "application/json", buf.Bytes())
		default:
			writeAnswer(w, r, http.StatusNotFound, "text/plain; charset=utf-8",
				[]byte("This view has / and /status.json.\n"))
		}
	})
}

// ListenAndServe binds 127.0.0.1:<port>, invokes onListen with the bound URL,
// and serves until ctx is cancelled or the server stops.
func (s *Server) ListenAndServe(ctx context.Context, port int, onListen func(url string)) error {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return fmt.Errorf("cannot listen on port %d of 127.0.0.1 (%v): another view may be there. Give another with --port, or 0 for any that is free", port, err)
	}
	actualPort := ln.Addr().(*net.TCPAddr).Port
	allowedHosts := []string{
		fmt.Sprintf("127.0.0.1:%d", actualPort),
		fmt.Sprintf("localhost:%d", actualPort),
	}
	srv := &http.Server{
		Handler: s.Handler(allowedHosts),
	}

	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = srv.Close()
		case <-done:
		}
	}()

	if onListen != nil {
		onListen(fmt.Sprintf("http://127.0.0.1:%d/", actualPort))
	}

	serveErr := srv.Serve(ln)
	close(done)
	if errors.Is(serveErr, http.ErrServerClosed) && ctx.Err() != nil {
		return nil
	}
	return serveErr
}
