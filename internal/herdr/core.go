package herdr

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// Client opens a control or subscription connection to the selected local Core.
type Client interface {
	Open(context.Context, OpenOptions) (Session, error)
}

type OpenOptions struct {
	CoreID   string // pin a known Core, or leave empty for initial discovery
	Socket   string // the caller's HC_TERMINAL_SOCKET, only for identity checks
	Required []string
}

// A Session has a single caller. Close is idempotent and may run concurrently
// with that caller. After Subscribe only Next and Close are legal.
type Session interface {
	CoreID() string
	Require(coreID string, methods []string) error
	List(ctx context.Context, all bool) ([]Terminal, error)
	Get(ctx context.Context, address string) (Terminal, error)
	Run(context.Context, RunRequest) (Terminal, error)
	Send(ctx context.Context, address, text, condition string) (Submission, error)
	Read(ctx context.Context, address string) (Screen, error)
	Kill(ctx context.Context, address string) (Terminal, error)
	Remove(ctx context.Context, address string) error
	Subscribe(context.Context, Filter) (Snapshot, error)
	Next(context.Context) (Event, error)
	Close()
}

const (
	RoundLabel  = "factory.round"
	LaunchLabel = "factory.launch"
	LaunchEnv   = "FACTORY_LAUNCH_ID"
)

// StartupMethods is the complete capability check before launching a team.
func StartupMethods() []string {
	return []string{
		"terminal.list", "terminal.get", "terminal.run", "terminal.send",
		"terminal.read", "terminal.kill", "terminal.rm", "events.subscribe",
	}
}

// Terminal retains the root program's facts, not its foreground job, full
// argument list, title, messages, or subordinate OSC records.
type Terminal struct {
	Address, Name         string
	CWD, Program          string
	Labels                map[string]string
	State, Reason         string
	Keep                  bool
	PID                   uint32
	CreatedMS, FinishedMS uint64
	Status                string
	StatusMS, Turn        uint64
}

type RunRequest struct {
	Name, CWD         string
	Argv              []string
	RoundID, LaunchID string
	ClaudeConfigDir   string
}

type Submission struct {
	Started *bool
	Status  string
	Turn    uint64
}

func (s Submission) Confirmed() bool { return s.Started != nil && *s.Started }

type Screen struct {
	Text     string
	Complete bool
}

// One label selects a whole round or one launch in progress.
type Filter struct{ RoundID, LaunchID string }

func (f Filter) labels() (map[string]string, error) {
	switch {
	case f.RoundID != "" && f.LaunchID == "":
		return map[string]string{RoundLabel: f.RoundID}, nil
	case f.LaunchID != "" && f.RoundID == "":
		return map[string]string{LaunchLabel: f.LaunchID}, nil
	default:
		return nil, ErrInvalidRequest
	}
}

type Snapshot struct {
	Seq       uint64
	Terminals []Terminal
	Invalid   []string // malformed rows for known local addresses, never absences
}

// Event carries only the data used by the observation reducer. Missed is
// a replacement snapshot, not a continuation of the previous change list.
type Event struct {
	Seq            uint64
	Kind, Address  string
	Record         *Terminal
	Missed         *Snapshot
	Labels         map[string]string
	Status         string
	StatusMS, Turn uint64
	Keep           bool
}

var (
	ErrNotFound       = errors.New("hc: terminal not found")
	ErrProtocol       = errors.New("hc: invalid protocol reply")
	ErrDisconnected   = errors.New("hc: connection closed")
	ErrIncompatible   = errors.New("hc: incompatible Core protocol or missing method")
	ErrWrongCore      = errors.New("hc: different Core instance")
	ErrInvalidRequest = errors.New("hc: invalid local request")
)

// RPCError exposes a stable kind, never server-supplied message text or hints.
type RPCError struct{ Method, Kind string }

func (e *RPCError) Error() string        { return fmt.Sprintf("hc %s: %s", e.Method, e.Kind) }
func (e *RPCError) Is(target error) bool { return target == ErrNotFound && e.Kind == "not_found" }

// Default resolves hc at most once per command, and only if the command
// actually needs a connection. An unavailable client never selects a fallback.
func Default(c Client) Client {
	if c != nil {
		return c
	}
	return lazyClient{find: sync.OnceValues(FindCore)}
}

type lazyClient struct{ find func() (Client, error) }

func (c lazyClient) Open(ctx context.Context, o OpenOptions) (Session, error) {
	client, err := c.find()
	if err != nil {
		return nil, err
	}
	return client.Open(ctx, o)
}

type connector struct{ path string }

// FindCore never wakes Core. There is no fallback to another executable.
func FindCore() (Client, error) {
	p, err := exec.LookPath("hc")
	if err != nil || !filepath.IsAbs(p) {
		return nil, fmt.Errorf("hc: %w", exec.ErrNotFound)
	}
	return connector{path: p}, nil
}

func (c connector) Open(ctx context.Context, opts OpenOptions) (Session, error) {
	cmd := exec.Command(c.path, "connect")
	if opts.Socket != "" && opts.Socket != os.Getenv("HC_SOCKET") {
		cmd.Env = append(os.Environ(), "HC_SOCKET="+opts.Socket)
	}
	return openSession(ctx, cmd, opts)
}

func openSession(ctx context.Context, cmd *exec.Cmd, opts OpenOptions) (Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s, err := startConnector(cmd)
	if err != nil {
		return nil, err
	}
	var hello struct {
		Core       struct{ ID string } `json:"core"`
		Generation int                 `json:"generation"`
		Version    string              `json:"version"`
		Framed     *bool               `json:"framed"`
		Methods    []string            `json:"methods"`
	}
	err = s.call(ctx, "hello", map[string]any{"generation": 1, "framed": false}, &hello)
	if err != nil {
		s.Close()
		return nil, err
	}
	s.id = hello.Core.ID
	for _, method := range hello.Methods {
		s.methods[method] = true
	}
	if hello.Generation != 1 || hello.Framed == nil || *hello.Framed || strings.TrimSpace(s.id) == "" || hello.Version == "" || len(s.methods) == 0 {
		s.Close()
		return nil, ErrIncompatible
	}
	if err := s.Require(opts.CoreID, opts.Required); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *session) Require(coreID string, methods []string) error {
	if coreID != "" && s.id != coreID {
		return ErrWrongCore
	}
	for _, method := range methods {
		if !s.methods[method] {
			return ErrIncompatible
		}
	}
	return nil
}

func (s *session) CoreID() string { return s.id }

func (s *session) List(ctx context.Context, all bool) ([]Terminal, error) {
	var list terminalList
	if err := s.call(ctx, "terminal.list", map[string]bool{"all": all}, &list); err != nil {
		return nil, err
	}
	snap, err := list.snapshot(false)
	if err != nil {
		return nil, s.invalid()
	}
	return snap.Terminals, nil
}

func (s *session) terminal(ctx context.Context, method, address string) (Terminal, error) {
	if !round.AddressShaped(address) {
		return Terminal{}, ErrInvalidRequest
	}
	var result wireTerminal
	if err := s.call(ctx, method, map[string]string{"terminal": address}, &result); err != nil {
		return Terminal{}, err
	}
	t, err := result.terminal()
	if err != nil || t.Address != address {
		return Terminal{}, s.invalid()
	}
	return t, nil
}

func (s *session) Get(ctx context.Context, address string) (Terminal, error) {
	return s.terminal(ctx, "terminal.get", address)
}
func (s *session) Kill(ctx context.Context, address string) (Terminal, error) {
	return s.terminal(ctx, "terminal.kill", address)
}

func (s *session) Run(ctx context.Context, r RunRequest) (Terminal, error) {
	if r.Name == "" || round.AddressShaped(r.Name) || r.RoundID == "" || r.LaunchID == "" ||
		!filepath.IsAbs(r.CWD) || len(r.Argv) == 0 || !filepath.IsAbs(r.Argv[0]) {
		return Terminal{}, ErrInvalidRequest
	}
	env := map[string]string{LaunchEnv: r.LaunchID}
	if r.ClaudeConfigDir != "" {
		env["CLAUDE_CONFIG_DIR"] = r.ClaudeConfigDir
	}
	params := map[string]any{
		"name": r.Name, "cwd": r.CWD, "argv": r.Argv, "env": env,
		"labels":    map[string]string{RoundLabel: r.RoundID, LaunchLabel: r.LaunchID},
		"no_parent": true, "no_notify": true, "keep": false, "rm": false, "wait": false,
	}
	var result wireTerminal
	if err := s.call(ctx, "terminal.run", params, &result); err != nil {
		return Terminal{}, err
	}
	t, err := result.terminal()
	if err != nil || t.Name != r.Name || t.Program != r.Argv[0] || t.CWD != r.CWD || t.Keep || t.PID == 0 ||
		t.Labels[RoundLabel] != r.RoundID || t.Labels[LaunchLabel] != r.LaunchID {
		return Terminal{}, s.invalid()
	}
	return t, nil
}

func (s *session) Send(ctx context.Context, address, text, condition string) (Submission, error) {
	if !round.AddressShaped(address) || (condition != "" && condition != "working" && condition != "idle") {
		return Submission{}, ErrInvalidRequest
	}
	p := map[string]any{"terminal": address, "text": text, "wait": false}
	if condition != "" {
		p["if"] = condition
	}
	var sent struct {
		Started *bool   `json:"started"`
		Turn    *uint64 `json:"turn"`
		Status  string  `json:"status"`
	}
	if err := s.call(ctx, "terminal.send", p, &sent); err != nil {
		return Submission{}, err
	}
	if sent.Turn == nil {
		return Submission{}, s.invalid()
	}
	return Submission{Started: sent.Started, Turn: *sent.Turn, Status: rootWord(sent.Status)}, nil
}

func (s *session) Read(ctx context.Context, address string) (Screen, error) {
	if !round.AddressShaped(address) {
		return Screen{}, ErrInvalidRequest
	}
	var screen struct {
		Text     *string `json:"text"`
		Complete *bool   `json:"complete"`
		How      string  `json:"how"`
	}
	if err := s.call(ctx, "terminal.read", map[string]any{"terminal": address, "lines": 0}, &screen); err != nil {
		return Screen{}, err
	}
	if screen.Text == nil || screen.Complete == nil || screen.How != "screen" {
		return Screen{}, s.invalid()
	}
	return Screen{Text: *screen.Text, Complete: *screen.Complete}, nil
}

func (s *session) Remove(ctx context.Context, address string) error {
	if !round.AddressShaped(address) {
		return ErrInvalidRequest
	}
	var result struct {
		Removed string `json:"removed"`
	}
	if err := s.call(ctx, "terminal.rm", map[string]string{"terminal": address}, &result); err != nil {
		return err
	}
	if result.Removed != address {
		return s.invalid()
	}
	return nil
}
