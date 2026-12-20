package agents

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/boundedexec"
	"github.com/andrearaponi/walden-agentic-factory/internal/spool"
)

func emitLifecycle(absFactory string, opts Options, action, severity, name string, row *Row, address string) {
	attrs := map[string]any{
		"agent.action": action,
		"agent.name":   name,
	}
	if row != nil {
		attrs["agent.role"] = row.Role
		attrs["agent.kind"] = row.Kind
	}
	if address != "" {
		attrs["agent.pane"] = address
	}
	spool.EmitLog(absFactory, spool.Log{
		EventName: "agent.lifecycle",
		Time:      opts.now()(),
		Body:      "",
		Severity:  severity,
		Item:      "",
		Attrs:     attrs,
	}, opts.stderr())
}

func launchServe(ctx context.Context, absFactory string, opts Options) {
	runner := opts.StartServe
	if runner == nil {
		afterFn := opts.after()
		runner = func(ctx context.Context, factoryDir string) (string, string) {
			return osStartServe(ctx, factoryDir, afterFn)
		}
	}
	stdout, why := runner(ctx, absFactory)
	if why == "" {
		if stdout != "" {
			trimmed := strings.TrimSuffix(stdout, "\n")
			for _, line := range strings.Split(trimmed, "\n") {
				fmt.Fprintln(opts.stdout(), strings.TrimSuffix(line, "\r"))
			}
		}
		return
	}
	collapsed := strings.Join(strings.Fields(why), " ")
	if collapsed == "" {
		collapsed = "error"
	}
	fmt.Fprintf(opts.stderr(), "agents: factory serve did not start (%s): bin/factory serve --detach starts it\n", collapsed)
}

func osStartServe(ctx context.Context, absFactory string, afterFn func(time.Duration) <-chan time.Time) (stdout, why string) {
	program := filepath.Join(absFactory, "bin", "factory")
	if _, err := os.Stat(program); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", "no bin/factory"
		}
		return "", osErrReason(err)
	}

	cmd := exec.Command(program, "serve", "--detach", "--factory", absFactory)
	r := boundedexec.Run(ctx, cmd, afterFn, DaemonTimeout, boundedexec.Capture)
	switch r.Outcome {
	case boundedexec.TimedOut:
		return "", "no answer in 30 s"
	case boundedexec.StartFailed:
		if errors.Is(r.Err, fs.ErrNotExist) || errors.Is(r.Err, exec.ErrNotFound) {
			return "", "no bin/factory"
		}
	case boundedexec.Completed:
		if r.Err == nil {
			return r.Stdout, ""
		}
		if line := lastNonEmptyLine(r.Stderr); line != "" {
			return "", line
		}
		var exitErr *exec.ExitError
		if errors.As(r.Err, &exitErr) {
			return "", fmt.Sprintf("exit %d", exitErr.ExitCode())
		}
	}
	return "", osErrReason(r.Err)
}

func lastNonEmptyLine(s string) string {
	last := ""
	for _, line := range strings.Split(s, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			last = trimmed
		}
	}
	return last
}

func osErrReason(err error) string {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return errno.Error()
	}
	var pathErr *os.PathError
	if errors.As(err, &pathErr) && pathErr.Err != nil {
		return pathErr.Err.Error()
	}
	return err.Error()
}
