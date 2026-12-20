package herdr

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

func rootWord(word string) string {
	switch word {
	case "idle", "working", "blocked", "done", "error":
		return word
	}
	return "unknown"
}

type rootStatus struct {
	State string `json:"state"`
}

// Only decode facts the factory needs. In particular, foreground.cwd and
// foreground.pid can change several times within a single worker turn.
type wireTerminal struct {
	Address    string            `json:"address"`
	Name       string            `json:"name"`
	CWD        string            `json:"cwd"`
	Argv       []string          `json:"argv"`
	Labels     map[string]string `json:"labels"`
	State      string            `json:"state"`
	Reason     string            `json:"reason"`
	Keep       bool              `json:"keep"`
	PID        uint32            `json:"pid"`
	CreatedMS  uint64            `json:"created_ms"`
	FinishedMS uint64            `json:"finished_ms"`
	Status     rootStatus        `json:"status"`
	StatusMS   uint64            `json:"status_ms"`
	Turn       uint64            `json:"turn"`
}

func (w wireTerminal) terminal() (Terminal, error) {
	if !round.AddressShaped(w.Address) || w.Labels == nil || w.CreatedMS == 0 || len(w.Argv) == 0 || w.Argv[0] == "" ||
		!filepath.IsAbs(w.CWD) || (w.State != "live" && w.State != "finished") || (w.State == "live" && w.FinishedMS != 0) {
		return Terminal{}, ErrProtocol
	}
	return Terminal{Address: w.Address, Name: w.Name, CWD: w.CWD, Program: w.Argv[0], Labels: w.Labels,
		State: w.State, Reason: w.Reason, Keep: w.Keep, PID: w.PID, CreatedMS: w.CreatedMS, FinishedMS: w.FinishedMS,
		Status: rootWord(w.Status.State), StatusMS: w.StatusMS, Turn: w.Turn}, nil
}

type terminalList struct {
	Seq     *uint64           `json:"seq"`
	Channel *uint32           `json:"channel"`
	Rows    []json.RawMessage `json:"terminals"`
}

// A list used for preflight must be complete. A subscription can isolate a
// malformed row if its address is unambiguous, without inventing an exit.
func (l terminalList) snapshot(stream bool) (Snapshot, error) {
	if l.Rows == nil || (stream && (l.Seq == nil || l.Channel != nil)) {
		return Snapshot{}, ErrProtocol
	}
	snap := Snapshot{Terminals: make([]Terminal, 0, len(l.Rows))}
	if l.Seq != nil {
		snap.Seq = *l.Seq
	}
	names, seen := map[string]bool{}, map[string]bool{}
	for _, raw := range l.Rows {
		var key struct {
			Address string `json:"address"`
		}
		if json.Unmarshal(raw, &key) != nil {
			return Snapshot{}, ErrProtocol
		}
		if strings.Contains(key.Address, "/") {
			continue
		}
		if !round.AddressShaped(key.Address) || seen[key.Address] {
			return Snapshot{}, ErrProtocol
		}
		seen[key.Address] = true
		var w wireTerminal
		decodeErr := json.Unmarshal(raw, &w)
		t, err := w.terminal()
		if decodeErr != nil || err != nil {
			if !stream {
				return Snapshot{}, ErrProtocol
			}
			snap.Invalid = append(snap.Invalid, key.Address)
			continue
		}
		if t.State == "live" && t.Name != "" {
			if names[t.Name] {
				return Snapshot{}, ErrProtocol
			}
			names[t.Name] = true
		}
		snap.Terminals = append(snap.Terminals, t)
	}
	return snap, nil
}

func (s *session) Subscribe(ctx context.Context, f Filter) (Snapshot, error) {
	labels, err := f.labels()
	if err != nil {
		return Snapshot{}, err
	}
	var list terminalList
	if err := s.call(ctx, "events.subscribe", map[string]any{"labels": labels}, &list); err != nil {
		return Snapshot{}, err
	}
	s.stream = true
	snap, err := list.snapshot(true)
	if err != nil {
		return Snapshot{}, s.invalid()
	}
	return snap, nil
}

func (s *session) Next(ctx context.Context) (Event, error) {
	if !s.stream {
		return Event{}, ErrInvalidRequest
	}
	line, err := s.receive(ctx)
	if err != nil {
		return Event{}, err
	}
	e, err := decodeEvent(line)
	if err != nil {
		return Event{}, s.invalid()
	}
	return e, nil
}

func decodeEvent(line []byte) (Event, error) {
	var msg struct {
		Version string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Method  string          `json:"method"`
		Params  struct {
			terminalList
			Type     string          `json:"type"`
			Terminal string          `json:"terminal"`
			Data     json.RawMessage `json:"data"`
		} `json:"params"`
	}
	if json.Unmarshal(line, &msg) != nil || msg.ID != nil || msg.Version != "2.0" || msg.Params.Seq == nil {
		return Event{}, ErrProtocol
	}
	p := msg.Params
	e := Event{Kind: msg.Method, Seq: *p.Seq}
	switch msg.Method {
	case "heartbeat":
		return e, nil
	case "missed":
		snap, err := p.snapshot(true)
		if err != nil {
			return Event{}, err
		}
		e.Missed = &snap
	case "event":
		if strings.Contains(p.Terminal, "/") || p.Type == "doc" {
			e.Kind = "ignored"
			return e, nil
		}
		if !round.AddressShaped(p.Terminal) || p.Type == "" {
			return Event{}, ErrProtocol
		}
		e.Address = p.Terminal
		e.Kind = p.Type
		if !e.decodeData(p.Data) {
			e.Kind = "invalid"
		}
	default:
		return Event{}, ErrProtocol
	}
	return e, nil
}

func (e *Event) setRecord(w wireTerminal) bool {
	t, err := w.terminal()
	if err != nil || t.Address != e.Address {
		return false
	}
	e.Record = &t
	return true
}

func (e *Event) decodeData(raw json.RawMessage) bool {
	switch e.Kind {
	case "created", "restarted":
		var w wireTerminal
		return json.Unmarshal(raw, &w) == nil && e.setRecord(w)
	case "labels":
		var data struct {
			Labels map[string]string `json:"labels"`
			Record *wireTerminal     `json:"record"`
		}
		if json.Unmarshal(raw, &data) != nil || data.Labels == nil {
			return false
		}
		e.Labels = data.Labels
		return data.Record == nil || e.setRecord(*data.Record)
	case "keep":
		var data struct {
			Keep *bool `json:"keep"`
		}
		if json.Unmarshal(raw, &data) != nil || data.Keep == nil {
			return false
		}
		e.Keep = *data.Keep
	case "status":
		var data struct {
			Status   json.RawMessage `json:"status"`
			StatusMS uint64          `json:"status_ms"`
		}
		var root rootStatus
		if json.Unmarshal(raw, &data) != nil || json.Unmarshal(data.Status, &root) != nil {
			return false
		}
		e.Status, e.StatusMS = rootWord(root.State), data.StatusMS
	case "turn":
		var data struct {
			Turn *uint64 `json:"turn"`
		}
		if json.Unmarshal(raw, &data) != nil || data.Turn == nil {
			return false
		}
		e.Turn = *data.Turn
	case "lost", "finished", "removed":
		return len(raw) > 0 && raw[0] == '{'
	default:
		e.Kind = "ignored"
	}
	return true
}
