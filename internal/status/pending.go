package status

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

const pendingMaxWidth = 80

// PendingAssistant holds the plain-text pending hand-off view for the assistant.
type PendingAssistant struct {
	State     string            // "open", "held", or "closed"
	Merges    []PendingMerge    // populated only when State == "open"
	Questions []PendingQuestion // populated only when State == "open"
}

// PendingMerge describes one open local merge request for an item and repository.
type PendingMerge struct {
	Item            string
	Repo            string
	FirstRequestSeq int64
	AskedAt         string // local YYYY-MM-DD HH:MM of first request
	AgeMin          int    // max(0, floor((now - firstAt) / 1 minute))
	SinceResumeMin  *int   // non-nil only when firstAt is strictly before last round.resume
	Commit          string // latest requested 7-char head commit
	Against         string // latest requested 7-char integration base commit
}

// PendingQuestion describes one unanswered blocking question for the assistant.
type PendingQuestion struct {
	Number         int
	Item           string // empty for round-level (item: null) questions
	AskedAt        string // local YYYY-MM-DD HH:MM of question.asked
	AgeMin         int    // max(0, floor((now - askedAt) / 1 minute))
	SinceResumeMin *int   // non-nil only when askedAt is strictly before last round.resume
}

func isRoundClosed(factoryDir string, state *board.State) bool {
	if state != nil && state.Status == "closed" {
		return true
	}
	if factoryDir == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(factoryDir, "state", "closed"))
	return err == nil && info.Mode().IsRegular()
}

func waitingMinutes(now, since time.Time) int {
	if since.IsZero() {
		return 0
	}
	d := now.Sub(since)
	if d <= 0 {
		return 0
	}
	return int(d / time.Minute)
}

func buildPendingAssistant(factoryDir string, events []board.Event, state *board.State, now time.Time, zone *time.Location) *PendingAssistant {
	if isRoundClosed(factoryDir, state) {
		return &PendingAssistant{State: "closed"}
	}
	if state != nil && state.Status == "held" {
		return &PendingAssistant{State: "held"}
	}

	resumedAt, hasResume := round.LastResumeTime(events, state)
	sinceResume := func(openedAt time.Time) *int {
		if !openedAt.IsZero() && hasResume && openedAt.Before(resumedAt) {
			m := waitingMinutes(now, resumedAt)
			return &m
		}
		return nil
	}

	openMerges := round.OpenMerges(events, state)
	merges := make([]PendingMerge, 0, len(openMerges))
	for _, om := range openMerges {
		askedAt := ""
		if !om.At.IsZero() {
			askedAt = om.At.In(zone).Format("2006-01-02 15:04")
		}
		merges = append(merges, PendingMerge{
			Item:            om.Item,
			Repo:            om.Repo,
			FirstRequestSeq: om.FirstRequestSeq,
			AskedAt:         askedAt,
			AgeMin:          waitingMinutes(now, om.At),
			SinceResumeMin:  sinceResume(om.At),
			Commit:          short7(om.Commit),
			Against:         short7(om.Against),
		})
	}

	var openQs []*board.Question
	if state != nil {
		for _, q := range state.Questions {
			if q == nil || q.Answered != "" || !q.Blocking || q.Audience != "assistant" {
				continue
			}
			openQs = append(openQs, q)
		}
	}
	sort.Slice(openQs, func(i, j int) bool {
		return openQs[i].Number < openQs[j].Number
	})

	questions := make([]PendingQuestion, 0, len(openQs))
	for _, q := range openQs {
		askedAt, _ := round.ParseTime(q.Asked)
		questions = append(questions, PendingQuestion{
			Number:         q.Number,
			Item:           q.Item,
			AskedAt:        formatLocalTime(q.Asked, zone),
			AgeMin:         waitingMinutes(now, askedAt),
			SinceResumeMin: sinceResume(askedAt),
		})
	}

	return &PendingAssistant{
		State:     "open",
		Merges:    merges,
		Questions: questions,
	}
}

func formatPendingAssistant(w io.Writer, p *PendingAssistant) error {
	if _, err := fmt.Fprintln(w, "== Pending for assistant"); err != nil {
		return err
	}
	switch p.State {
	case "closed":
		_, err := fmt.Fprintln(w, "  round closed: no action needed")
		return err
	case "held":
		_, err := fmt.Fprintln(w, "  round paused: no action needed while held")
		return err
	}
	if len(p.Merges) == 0 && len(p.Questions) == 0 {
		_, err := fmt.Fprintln(w, "  none")
		return err
	}

	for _, m := range p.Merges {
		item := normalizeInline(m.Item)
		repo := normalizeInline(m.Repo)
		hdr := fmt.Sprintf("  merge %s %s", item, repo)
		if utf8.RuneCountInString(hdr) <= pendingMaxWidth {
			if _, err := fmt.Fprintln(w, hdr); err != nil {
				return err
			}
		} else {
			if _, err := fmt.Fprintf(w, "  merge %s\n", cutRunes(item, 72)); err != nil {
				return err
			}
			if _, err := fmt.Fprintf(w, "    repo %s\n", cutRunes(repo, 71)); err != nil {
				return err
			}
		}

		age := formatPendingAge(m.AgeMin, m.SinceResumeMin)
		recheck := fmt.Sprintf("recheck %s against %s", m.Commit, m.Against)
		full := fmt.Sprintf("    #%d %s, %s, %s", m.FirstRequestSeq, m.AskedAt, age, recheck)
		if utf8.RuneCountInString(full) <= pendingMaxWidth {
			if _, err := fmt.Fprintln(w, full); err != nil {
				return err
			}
		} else {
			meta := fmt.Sprintf("    #%d %s, %s", m.FirstRequestSeq, m.AskedAt, age)
			if utf8.RuneCountInString(meta) <= pendingMaxWidth {
				if _, err := fmt.Fprintln(w, meta); err != nil {
					return err
				}
			} else {
				if _, err := fmt.Fprintf(w, "    #%d %s\n", m.FirstRequestSeq, m.AskedAt); err != nil {
					return err
				}
				if _, err := fmt.Fprintf(w, "    %s\n", age); err != nil {
					return err
				}
			}
			if _, err := fmt.Fprintf(w, "    %s\n", recheck); err != nil {
				return err
			}
		}
	}

	for _, q := range p.Questions {
		age := formatPendingAge(q.AgeMin, q.SinceResumeMin)
		if q.Item == "" {
			line := fmt.Sprintf("  question %d, %s, %s", q.Number, q.AskedAt, age)
			if utf8.RuneCountInString(line) <= pendingMaxWidth {
				if _, err := fmt.Fprintln(w, line); err != nil {
					return err
				}
			} else {
				if _, err := fmt.Fprintf(w, "  question %d, %s\n", q.Number, q.AskedAt); err != nil {
					return err
				}
				if _, err := fmt.Fprintf(w, "    %s\n", age); err != nil {
					return err
				}
			}
			continue
		}

		item := normalizeInline(q.Item)
		full := fmt.Sprintf("  question %d (%s), %s, %s", q.Number, item, q.AskedAt, age)
		if utf8.RuneCountInString(full) <= pendingMaxWidth {
			if _, err := fmt.Fprintln(w, full); err != nil {
				return err
			}
			continue
		}
		hdr := fmt.Sprintf("  question %d (%s)", q.Number, item)
		if utf8.RuneCountInString(hdr) <= pendingMaxWidth {
			if _, err := fmt.Fprintln(w, hdr); err != nil {
				return err
			}
		} else {
			if _, err := fmt.Fprintf(w, "  question %d\n", q.Number); err != nil {
				return err
			}
			if _, err := fmt.Fprintf(w, "    item %s\n", cutRunes(item, 71)); err != nil {
				return err
			}
		}
		meta := fmt.Sprintf("    %s, %s", q.AskedAt, age)
		if utf8.RuneCountInString(meta) <= pendingMaxWidth {
			if _, err := fmt.Fprintln(w, meta); err != nil {
				return err
			}
		} else {
			if _, err := fmt.Fprintf(w, "    %s\n", q.AskedAt); err != nil {
				return err
			}
			if _, err := fmt.Fprintf(w, "    %s\n", age); err != nil {
				return err
			}
		}
	}
	return nil
}

func formatPendingAge(ageMin int, sinceResume *int) string {
	if sinceResume == nil {
		return fmt.Sprintf("%d min", ageMin)
	}
	return fmt.Sprintf("%d min (%d min since resume)", ageMin, *sinceResume)
}

func normalizeInline(s string) string {
	return strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(s)
}
