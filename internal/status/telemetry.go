package status

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// readTelemetryLine builds the read-only "telemetry: ..." summary line without
// creating, modifying, or removing any file under state/telemetry/.
func readTelemetryLine(factoryDir string, zone *time.Location) string {
	folder := filepath.Join(factoryDir, "state", "telemetry")

	var size int64
	if info, err := os.Stat(filepath.Join(folder, "events.jsonl")); err == nil && !info.IsDir() {
		size = info.Size()
	}

	var offset int64
	if raw, err := os.ReadFile(filepath.Join(folder, "cursors.json")); err == nil {
		if parsed, ok := parseCursorOffset(raw); ok && parsed >= 0 && parsed <= size {
			offset = parsed
		}
	}
	pending := size - offset

	daemon := probeTelemetryDaemon(folder)
	export := readTelemetryLast(folder, zone)

	return fmt.Sprintf("telemetry: %d bytes not exported, %s, %s", pending, daemon, export)
}

func parseCursorOffset(raw []byte) (int64, bool) {
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return 0, false
	}
	sources, ok := doc["sources"].(map[string]any)
	if !ok {
		return 0, false
	}
	ev, ok := sources["events.jsonl"].(map[string]any)
	if !ok {
		return 0, false
	}
	val, exists := ev["offset"]
	if !exists {
		return 0, false
	}
	num, ok := val.(float64)
	if !ok || math.IsNaN(num) || math.IsInf(num, 0) || math.Trunc(num) != num {
		return 0, false
	}
	return int64(num), true
}

func probeTelemetryDaemon(folder string) string {
	lockPath := filepath.Join(folder, "daemon.lock")
	fd, err := syscall.Open(lockPath, syscall.O_RDONLY, 0)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOENT) {
		return "daemon not running"
	}
	if err != nil {
		return "daemon state cannot be read"
	}
	defer syscall.Close(fd)

	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
		_ = syscall.Flock(fd, syscall.LOCK_UN)
		return "daemon not running"
	}
	pid := "unknown"
	if raw, err := os.ReadFile(filepath.Join(folder, "daemon.pid")); err == nil {
		trimmed := strings.TrimSpace(string(raw))
		if _, ok := parseNonNegInt(trimmed); ok && trimmed != "" {
			pid = trimmed
		}
	}
	return fmt.Sprintf("daemon running (pid %s)", pid)
}

func readTelemetryLast(folder string, zone *time.Location) string {
	raw, err := os.ReadFile(filepath.Join(folder, "last.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return "no export has run yet"
	}
	if err != nil {
		return "last export cannot be read"
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return "last export cannot be read"
	}
	tsVal, ok := doc["time"].(float64)
	if !ok || math.IsNaN(tsVal) || math.IsInf(tsVal, 0) {
		return "last export cannot be read"
	}
	sec := int64(tsVal)
	nsec := int64((tsVal - float64(sec)) * 1e9)
	when := time.Unix(sec, nsec).In(zone).Format("2006-01-02 15:04:05")
	if okFlag, _ := doc["ok"].(bool); okFlag {
		return fmt.Sprintf("last export %s ok", when)
	}
	detail := ""
	if v, exists := doc["detail"]; exists && v != nil {
		detail = fmt.Sprint(v)
	}
	return fmt.Sprintf("last export %s failed (%s)", when, cutRunes(detail, 120))
}
