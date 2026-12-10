package checks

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
)

const (
	deliveryMaxBytes    = 20000
	deliveryReasonBytes = 300
	deliveryDetailLines = 11
	deliveryErrorLines  = 4
)

func runDeliveryChecks(ctx context.Context, absFactory, top string, posArgs []string, stdout, stderr io.Writer) (passed, unchecked []string, findings int) {
	checksDir := filepath.Join(absFactory, "checks")
	entries, err := os.ReadDir(checksDir)
	if err != nil {
		return nil, nil, 0
	}
	var files []string
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".delivery.sh") {
			continue
		}
		files = append(files, name)
	}
	sort.Strings(files)

	for _, file := range files {
		name := strings.TrimSuffix(file, ".delivery.sh")
		fullPath := filepath.Join(checksDir, file)
		info, statErr := os.Stat(fullPath)
		if statErr != nil || !info.Mode().IsRegular() {
			unchecked = append(unchecked, name)
			fmt.Fprintf(stderr, "factory preflight: checks/%s of this factory is not a file, so it did not check: it is a folder, or a link that leads nowhere\n", file)
			continue
		}

		tmpFile, tmpErr := os.CreateTemp("", "factory-preflight-*")
		if tmpErr != nil {
			unchecked = append(unchecked, name)
			fmt.Fprintf(stderr, "factory preflight: no temporary file for checks/%s: %v\n", file, tmpErr)
			continue
		}
		tmpPath := tmpFile.Name()

		devNull, devErr := os.Open(os.DevNull)
		if devErr != nil {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
			unchecked = append(unchecked, name)
			fmt.Fprintf(stderr, "factory preflight: cannot open %s for checks/%s: %v\n", os.DevNull, file, devErr)
			continue
		}

		args := append([]string{fullPath}, posArgs...)
		cmd := exec.CommandContext(ctx, "bash", args...)
		cmd.Dir = top
		cmd.Env = withEnvVar(os.Environ(), "ROOT", absFactory)
		cmd.Stdin = devNull
		cmd.Stdout = tmpFile
		cmd.Stderr = tmpFile

		runErr := cmd.Run()
		_ = devNull.Close()
		_ = tmpFile.Close()

		rawOut, _ := os.ReadFile(tmpPath)
		_ = os.Remove(tmpPath)

		sanitized := sanitizeDeliveryBytes(rawOut, deliveryMaxBytes)
		lines := splitSanitizedLines(sanitized)

		if runErr == nil {
			passed = append(passed, name)
			continue
		}

		var exitErr *exec.ExitError
		if !errors.As(runErr, &exitErr) {
			unchecked = append(unchecked, name)
			fmt.Fprintf(stderr, "factory preflight: the check %s of this factory could not start: %v\n", name, runErr)
			continue
		}

		code := exitErr.ExitCode()
		if code == 1 {
			findings++
			reason := "this check of the factory refused the head, and printed no reason"
			if len(lines) > 0 && len(lines[0]) > 0 {
				reason = cutBytes(string(lines[0]), deliveryReasonBytes)
			}
			fmt.Fprintf(stdout, "REFUSED %s: %s\n", name, reason)
			if len(lines) > 1 {
				rest := lines[1:]
				shown := rest
				if len(shown) > deliveryDetailLines {
					shown = shown[:deliveryDetailLines]
				}
				for _, line := range shown {
					writeDetail(stdout, string(line))
				}
				if len(rest) > deliveryDetailLines {
					more := 0
					for _, line := range rest[deliveryDetailLines:] {
						if len(line) > 0 {
							more++
						}
					}
					if more > 0 {
						fmt.Fprintf(stdout, "  and %d more line(s), which are not shown\n", more)
					}
				}
			}
			continue
		}

		unchecked = append(unchecked, name)
		fmt.Fprintf(stderr, "factory preflight: the check %s of this factory could not check: it ended with status %d\n", name, code)
		limit := len(lines)
		if limit > deliveryErrorLines {
			limit = deliveryErrorLines
		}
		for _, line := range lines[:limit] {
			writeDetail(stderr, string(line))
		}
	}
	return passed, unchecked, findings
}

func sanitizeDeliveryBytes(raw []byte, maxBytes int) []byte {
	out := make([]byte, 0, minInt(len(raw), maxBytes))
	for _, b := range raw {
		if (b <= 0x08) || (b >= 0x0B && b <= 0x1F) || b == 0x7F {
			continue
		}
		out = append(out, b)
		if len(out) >= maxBytes {
			break
		}
	}
	return out
}

func splitSanitizedLines(sanitized []byte) [][]byte {
	trimmed := bytes.TrimRight(sanitized, "\n")
	if len(trimmed) == 0 {
		return nil
	}
	return bytes.Split(trimmed, []byte{'\n'})
}

func withEnvVar(env []string, key, val string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	for _, entry := range env {
		if !strings.HasPrefix(entry, prefix) {
			out = append(out, entry)
		}
	}
	return append(out, prefix+val)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
