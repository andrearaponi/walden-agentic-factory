package lock

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func parseAllDigits(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	trimmed := strings.TrimLeft(s, "0")
	if trimmed == "" {
		return 0, true
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, false
	}
	return n, true
}

func parseQueuePID(line string) int {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return 0
	}
	raw := fields[0]
	if raw == "" || raw[0] == '0' {
		return 0
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0
		}
	}
	p, err := strconv.Atoi(raw)
	if err != nil || p <= 0 {
		return 0
	}
	return p
}

func (r *runner) queueLargest() int {
	entries, err := os.ReadDir(r.queueDir)
	if err != nil {
		return 0
	}
	largest := 0
	for _, e := range entries {
		if n, ok := parseAllDigits(e.Name()); ok && n > largest {
			largest = n
		}
	}
	return largest
}

func (r *runner) queueLink(start int) bool {
	n := start
	for {
		target := filepath.Join(r.queueDir, strconv.Itoa(n))
		err := os.Link(r.minePath, target)
		if err == nil {
			r.turn = n
			return true
		}
		if !fileExists(target) {
			return false
		}
		n++
	}
}

func (r *runner) queueJoin() {
	_ = os.MkdirAll(r.queueDir, 0o755)
	largest := r.queueLargest()
	_ = os.WriteFile(r.minePath, []byte(fmt.Sprintf("%d %s\n", r.pid, r.absFactory)), 0o644)
	if !r.queueLink(largest + 1) {
		_ = os.Remove(r.minePath)
		fmt.Fprintf(r.stderr, "with-lock: cannot join the queue of %s: waiting without a turn\n", r.opts.Resource)
	}
}

func (r *runner) queueAhead() (ahead int, firstFile, firstLine string) {
	if r.turn > 0 {
		turnPath := filepath.Join(r.queueDir, strconv.Itoa(r.turn))
		if parseQueuePID(readFirstLine(turnPath)) != r.pid {
			if !fileExists(r.minePath) {
				_ = os.WriteFile(r.minePath, []byte(fmt.Sprintf("%d %s\n", r.pid, r.absFactory)), 0o644)
			}
			if err := os.Link(r.minePath, turnPath); err != nil {
				largest := r.queueLargest()
				_ = r.queueLink(largest + 1)
			}
		}
	}

	entries, err := os.ReadDir(r.queueDir)
	if err != nil {
		return 0, "", ""
	}
	first := 0
	for _, e := range entries {
		n, ok := parseAllDigits(e.Name())
		if !ok {
			continue
		}
		if r.turn > 0 && n >= r.turn {
			continue
		}
		p := filepath.Join(r.queueDir, e.Name())
		line := readFirstLine(p)
		entryPID := parseQueuePID(line)
		if entryPID == 0 {
			continue
		}
		if entryPID != r.pid && r.pidAlive(entryPID) {
			ahead++
			if first == 0 || n < first {
				first = n
				firstFile = p
				firstLine = line
			}
			continue
		}
		// Re-read before unlinking so a newly linked turn at this slot is not removed.
		line2 := readFirstLine(p)
		if parseQueuePID(line2) != entryPID {
			continue
		}
		_ = os.Remove(p)
		if entryPID != r.pid {
			_ = os.Remove(filepath.Join(r.locksDir, fmt.Sprintf(".%s.queue.%d", r.opts.Resource, entryPID)))
		}
	}
	return ahead, firstFile, firstLine
}

func (r *runner) queueLeave() {
	if r.turn == 0 {
		return
	}
	turnPath := filepath.Join(r.queueDir, strconv.Itoa(r.turn))
	if parseQueuePID(readFirstLine(turnPath)) == r.pid {
		_ = os.Remove(turnPath)
	}
	_ = os.Remove(r.minePath)
	r.turn = 0
}
