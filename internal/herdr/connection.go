package herdr

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"sync"
	"unicode/utf8"
)

// The plain protocol uses one message per line. Bound it before decoding,
// including the case where a broken peer never writes the newline.
const maxLine = 16 << 20

type session struct {
	cmd       *exec.Cmd
	in        io.WriteCloser
	out       io.ReadCloser
	stop      chan struct{}
	joined    chan struct{}
	lines     chan []byte
	closeOnce sync.Once

	id        string
	methods   map[string]bool
	requestID uint64
	stream    bool
}

func startConnector(cmd *exec.Cmd) (*session, error) {
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, ErrDisconnected
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, ErrDisconnected
	}
	// Do not capture connector stderr. It may include environment details.
	if err = cmd.Start(); err != nil {
		in.Close()
		out.Close()
		return nil, errors.New("hc: could not start connector")
	}
	s := &session{
		cmd: cmd, in: in, out: out, stop: make(chan struct{}), joined: make(chan struct{}),
		lines: make(chan []byte), methods: make(map[string]bool),
	}
	go s.readLines()
	return s, nil
}

func (s *session) Close() {
	s.closeOnce.Do(func() {
		close(s.stop)
		// Kill only this bridge. It may have woken a shared server.
		_ = s.cmd.Process.Kill()
		_ = s.in.Close()
		_ = s.out.Close()
		<-s.joined
		_ = s.cmd.Wait()
	})
}

func (s *session) readLines() {
	defer close(s.joined)
	defer close(s.lines)
	r := bufio.NewReader(s.out)
	for {
		var line []byte
		for {
			part, err := r.ReadSlice('\n')
			if len(line)+len(part) > maxLine || (err != nil && err != bufio.ErrBufferFull) {
				if len(part) == 0 && len(line) == 0 {
					return
				}
				// A truncated or oversized message is a protocol error.
				select {
				case s.lines <- nil:
				case <-s.stop:
				}
				return
			}
			line = append(line, part...)
			if err == nil {
				break
			}
		}
		select {
		case s.lines <- line:
		case <-s.stop:
			return
		}
	}
}

func (s *session) invalid() error { s.Close(); return ErrProtocol }

func (s *session) receive(ctx context.Context) ([]byte, error) {
	select {
	case <-ctx.Done():
		s.Close()
		return nil, ctx.Err()
	case line, ok := <-s.lines:
		if !ok {
			s.Close()
			return nil, ErrDisconnected
		}
		if len(line) == 0 || !utf8.Valid(line) {
			return nil, s.invalid()
		}
		return line, nil
	}
}

func (s *session) call(ctx context.Context, method string, params, result any) error {
	if s.stream {
		return ErrInvalidRequest
	}
	if method != "hello" && !s.methods[method] {
		return ErrIncompatible
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s.requestID++
	request, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": s.requestID, "method": method, "params": params})
	if err != nil || len(request) >= maxLine {
		return ErrInvalidRequest
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Cancellation must release a full stdin pipe, not just the reply reader.
	stop := context.AfterFunc(ctx, s.Close)
	_, err = s.in.Write(append(request, '\n'))
	stop()
	if err != nil || ctx.Err() != nil {
		s.Close()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrDisconnected
	}
	line, err := s.receive(ctx)
	if err != nil {
		return err
	}
	var reply struct {
		Version string          `json:"jsonrpc"`
		ID      uint64          `json:"id"`
		Result  json.RawMessage `json:"result"`
		Error   json.RawMessage `json:"error"`
	}
	if json.Unmarshal(line, &reply) != nil || reply.Version != "2.0" || reply.ID != s.requestID || (reply.Error == nil) == (reply.Result == nil) {
		return s.invalid()
	}
	if reply.Error != nil {
		var failure struct {
			Code *int `json:"code"`
			Data struct {
				Kind string `json:"kind"`
			} `json:"data"`
		}
		if json.Unmarshal(reply.Error, &failure) != nil || failure.Code == nil || failure.Data.Kind == "" {
			return s.invalid()
		}
		return &RPCError{Method: method, Kind: safeKind(failure.Data.Kind)}
	}
	if bytes.Equal(reply.Result, []byte("null")) || json.Unmarshal(reply.Result, result) != nil {
		return s.invalid()
	}
	return nil
}

func safeKind(kind string) string {
	switch kind {
	case "not_found", "name_taken", "blocked", "status_mismatch", "finished", "live",
		"spawn_failed", "unavailable", "invalid_params", "invalid_template",
		"unsupported_generation", "cancelled", "config", "machine_unknown":
		return kind
	}
	return "unknown"
}
