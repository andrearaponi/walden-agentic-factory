package status

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	checkBytesLimit = 64 * 1024
	checkLinesLimit = 20
	checkLineWidth  = 300
	checkStderrMax  = 120
	checkDrainGrace = 50 * time.Millisecond
)

func runChecks(ctx context.Context, factoryDir string, checkSeconds int) ([]string, error) {
	checksDir := filepath.Join(factoryDir, "checks")
	entries, err := os.ReadDir(checksDir)
	if err != nil {
		return nil, nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)

	var out []string
	for _, file := range names {
		if strings.HasPrefix(file, ".") || !strings.HasSuffix(file, ".status.sh") {
			continue
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		name := strings.TrimSuffix(file, ".status.sh")
		scriptPath := filepath.Join(checksDir, file)
		info, statErr := os.Stat(scriptPath)
		if statErr != nil || !info.Mode().IsRegular() {
			out = append(out, fmt.Sprintf(
				"%s: checks/%s is not a file, so this check of the factory did not run: it is a folder, or a link that leads nowhere",
				name, file))
			continue
		}

		exitCode, printed, errText, stopped, runErr := runOneCheck(ctx, factoryDir, scriptPath, checkSeconds)
		if runErr != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			out = append(out, fmt.Sprintf("%s: this check of the factory did not start (%v): checks/%s", name, runErr, file))
			continue
		}

		lines := cleanCheckLines(printed)
		shown := lines
		if len(shown) > checkLinesLimit {
			shown = shown[:checkLinesLimit]
		}
		for _, line := range shown {
			out = append(out, fmt.Sprintf("%s: %s", name, cutRunes(line, checkLineWidth)))
		}
		if len(lines) > checkLinesLimit {
			out = append(out, fmt.Sprintf(
				"%s: and %d more line(s), which are not shown: a check says in a few lines what somebody must look at",
				name, len(lines)-checkLinesLimit))
		}
		if stopped != "" {
			advice := "say less"
			if strings.HasPrefix(stopped, "took") {
				advice = "quicker"
			}
			out = append(out, fmt.Sprintf(
				"%s: this check of the factory %s and was stopped: what it printed may not be all. Make checks/%s %s",
				name, stopped, file, advice))
		} else if exitCode != 0 {
			errLines := cleanCheckLines(errText)
			detail := ""
			if len(errLines) > 0 {
				detail = fmt.Sprintf(" (%s)", cutRunes(errLines[0], checkStderrMax))
			}
			out = append(out, fmt.Sprintf(
				"%s: this check of the factory ended with status %d%s: what it printed may not be all. Fix checks/%s",
				name, exitCode, detail, file))
		}
	}
	return out, nil
}

func runOneCheck(ctx context.Context, factoryDir, scriptPath string, checkSeconds int) (exitCode int, printed, errText, stopped string, startErr error) {
	outR, outW, err := os.Pipe()
	if err != nil {
		return 0, "", "", "", err
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		_ = outR.Close()
		_ = outW.Close()
		return 0, "", "", "", err
	}

	cmd := exec.Command("bash", scriptPath)
	cmd.Dir = factoryDir
	cmd.Stdin = nil
	cmd.Env = append(os.Environ(), "ROOT="+factoryDir)
	cmd.Stdout = outW
	cmd.Stderr = errW
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := cmd.Start(); err != nil {
		_ = outR.Close()
		_ = outW.Close()
		_ = errR.Close()
		_ = errW.Close()
		return 0, "", "", "", err
	}
	// Close write ends in the parent immediately so EOF arrives once the child exits.
	_ = outW.Close()
	_ = errW.Close()

	var (
		mu         sync.Mutex
		totalBytes int64
		overLimit  bool
		outBuf     bytes.Buffer
		errBuf     bytes.Buffer
	)
	byteLimitCh := make(chan struct{}, 1)

	var wg sync.WaitGroup
	drain := func(r *os.File, dst *bytes.Buffer) {
		defer wg.Done()
		buf := make([]byte, 4096)
		for {
			n, readErr := r.Read(buf)
			if n > 0 {
				mu.Lock()
				rem := int64(checkBytesLimit) - totalBytes
				if rem > 0 {
					take := int64(n)
					if take > rem {
						take = rem
					}
					dst.Write(buf[:take])
				}
				totalBytes += int64(n)
				exceeded := totalBytes > checkBytesLimit
				if exceeded && !overLimit {
					overLimit = true
					select {
					case byteLimitCh <- struct{}{}:
					default:
					}
				}
				mu.Unlock()
				if exceeded {
					return
				}
			}
			if readErr != nil {
				if errors.Is(readErr, io.EOF) {
					return
				}
				return
			}
		}
	}

	wg.Add(2)
	go drain(outR, &outBuf)
	go drain(errR, &errBuf)

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- cmd.Wait()
	}()

	timer := time.NewTimer(time.Duration(checkSeconds) * time.Second)
	defer timer.Stop()

	var waitErr error
	select {
	case <-ctx.Done():
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = outR.Close()
		_ = errR.Close()
		wg.Wait()
		<-waitDone
		return 0, "", "", "", ctx.Err()

	case <-timer.C:
		stopped = fmt.Sprintf("took more than %d seconds", checkSeconds)
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = outR.Close()
		_ = errR.Close()
		wg.Wait()
		waitErr = <-waitDone

	case <-byteLimitCh:
		stopped = fmt.Sprintf("printed more than %d KB", checkBytesLimit/1024)
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = outR.Close()
		_ = errR.Close()
		wg.Wait()
		waitErr = <-waitDone

	case waitErr = <-waitDone:
		deadline := time.Now().Add(checkDrainGrace)
		_ = outR.SetReadDeadline(deadline)
		_ = errR.SetReadDeadline(deadline)
		wg.Wait()
		_ = outR.Close()
		_ = errR.Close()
		mu.Lock()
		exceeded := totalBytes > checkBytesLimit
		mu.Unlock()
		if exceeded {
			stopped = fmt.Sprintf("printed more than %d KB", checkBytesLimit/1024)
		}
	}

	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = 1
		}
	}

	return exitCode, outBuf.String(), errBuf.String(), stopped, nil
}

func cleanCheckLines(raw string) []string {
	valid := strings.ToValidUTF8(raw, "\uFFFD")
	valid = strings.ReplaceAll(valid, "\r\n", "\n")
	valid = strings.ReplaceAll(valid, "\r", "\n")
	rawLines := strings.Split(valid, "\n")
	out := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		cleaned := sanitizeCheckLine(line)
		if cleaned != "" {
			out = append(out, cleaned)
		}
	}
	return out
}

func sanitizeCheckLine(line string) string {
	var b strings.Builder
	b.Grow(len(line))
	for _, r := range line {
		if r == '\t' {
			b.WriteByte(' ')
			continue
		}
		if (r >= 0x00 && r <= 0x08) || (r >= 0x0B && r <= 0x1F) || (r >= 0x7F && r <= 0x9F) {
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}
