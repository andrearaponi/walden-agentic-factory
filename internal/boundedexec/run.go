// Package boundedexec runs short-lived factory helpers in private process groups.
package boundedexec

import (
	"context"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

type StdoutMode bool

const (
	Discard StdoutMode = false
	Capture StdoutMode = true
)

type Outcome int

const (
	Completed Outcome = iota // Err is the original wait result.
	PipeFailed
	StartFailed
	TimedOut
	Cancelled
)

type Result struct {
	Outcome        Outcome
	Err            error
	Stdout, Stderr string
}

type capture struct {
	reader, writer *os.File
	text           string
}

// Run owns an unstarted command. Only the foreground helper is waited for:
// descendants can inherit the writers and outlive a successful command.
func Run(ctx context.Context, cmd *exec.Cmd, after func(time.Duration) <-chan time.Time, limit time.Duration, mode StdoutMode) Result {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// nil connects to the null device. io.Discard would make Wait join a
	// hidden copy goroutine, potentially waiting forever for descendant EOF.
	cmd.Stdin, cmd.Stdout = nil, nil
	var stderr, stdout capture
	streams := []*capture{&stderr}
	if mode == Capture {
		streams = append(streams, &stdout)
	}
	for i, s := range streams {
		r, w, err := os.Pipe()
		if err != nil {
			for _, opened := range streams[:i] {
				_ = opened.writer.Close()
			}
			return Result{Outcome: PipeFailed, Err: err}
		}
		s.reader, s.writer = r, w
		defer r.Close()
	}
	cmd.Stderr = stderr.writer
	if mode == Capture {
		cmd.Stdout = stdout.writer
	}
	err := cmd.Start()
	for _, s := range streams {
		_ = s.writer.Close()
	}
	if err != nil {
		return Result{Outcome: StartFailed, Err: err}
	}

	var readers sync.WaitGroup
	for _, s := range streams {
		readers.Add(1)
		go func(s *capture) {
			defer readers.Done()
			data, _ := io.ReadAll(io.LimitReader(s.reader, 65536))
			s.text = string(data)
		}(s)
	}
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	var result Result
	select {
	case err := <-waited:
		deadline := time.Now().Add(50 * time.Millisecond)
		for _, s := range streams {
			if s.reader.SetReadDeadline(deadline) != nil {
				_ = s.reader.Close()
			}
		}
		readers.Wait()
		return Result{Outcome: Completed, Err: err, Stdout: stdout.text, Stderr: stderr.text}
	case <-after(limit):
		result.Outcome = TimedOut
	case <-ctx.Done():
		result.Outcome, result.Err = Cancelled, ctx.Err()
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	for _, s := range streams {
		_ = s.reader.Close()
	}
	readers.Wait()
	<-waited
	return result
}
