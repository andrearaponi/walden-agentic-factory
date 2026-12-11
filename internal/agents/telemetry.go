package agents

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/spool"
)

func emitLifecycle(absFactory string, opts Options, action, severity, name string, row *Row, pane string) {
	attrs := map[string]any{
		"agent.action": action,
		"agent.name":   name,
	}
	if row != nil {
		attrs["agent.role"] = row.Role
		attrs["agent.kind"] = row.Kind
	}
	if pane != "" {
		attrs["agent.pane"] = pane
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

func launchTelemetryDaemon(ctx context.Context, absFactory string, opts Options) {
	if !spool.TelemetryEnabled(absFactory) {
		return
	}
	runner := opts.StartDaemon
	if runner == nil {
		afterFn := opts.after()
		runner = func(ctx context.Context, factoryDir string) (string, string) {
			return osStartDaemon(ctx, factoryDir, afterFn)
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
	fmt.Fprintf(opts.stderr(), "agents: the telemetry daemon did not start (%s): bin/telemetry.py --daemon starts it\n", collapsed)
}

func osStartDaemon(ctx context.Context, absFactory string, afterFn func(time.Duration) <-chan time.Time) (stdout, why string) {
	program := filepath.Join(absFactory, "bin", "telemetry.py")
	if _, err := os.Stat(program); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", "no bin/telemetry.py"
		}
		return "", osErrReason(err)
	}

	cmd := exec.Command(program, "--daemon")
	cmd.Stdin = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	rOut, wOut, err := os.Pipe()
	if err != nil {
		return "", osErrReason(err)
	}
	rErr, wErr, err := os.Pipe()
	if err != nil {
		_ = rOut.Close()
		_ = wOut.Close()
		return "", osErrReason(err)
	}
	cmd.Stdout = wOut
	cmd.Stderr = wErr

	if err := cmd.Start(); err != nil {
		_ = rOut.Close()
		_ = wOut.Close()
		_ = rErr.Close()
		_ = wErr.Close()
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, exec.ErrNotFound) {
			return "", "no bin/telemetry.py"
		}
		return "", osErrReason(err)
	}
	_ = wOut.Close()
	_ = wErr.Close()

	var outBuf, errBuf bytes.Buffer
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(&outBuf, io.LimitReader(rOut, 65536))
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(&errBuf, io.LimitReader(rErr, 65536))
	}()

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- cmd.Wait()
	}()

	select {
	case waitErr := <-waitDone:
		deadline := time.Now().Add(50 * time.Millisecond)
		_ = rOut.SetReadDeadline(deadline)
		_ = rErr.SetReadDeadline(deadline)
		wg.Wait()
		_ = rOut.Close()
		_ = rErr.Close()
		if waitErr == nil {
			return outBuf.String(), ""
		}
		if line := lastNonEmptyLine(errBuf.String()); line != "" {
			return "", line
		}
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			return "", fmt.Sprintf("exit %d", exitErr.ExitCode())
		}
		return "", osErrReason(waitErr)

	case <-afterFn(DaemonTimeout):
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		_ = rOut.Close()
		_ = rErr.Close()
		wg.Wait()
		<-waitDone
		return "", "no answer in 30 s"

	case <-ctx.Done():
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		_ = rOut.Close()
		_ = rErr.Close()
		wg.Wait()
		<-waitDone
		return "", ctx.Err().Error()
	}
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
