package round

import (
	"sort"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// OpenMerge represents one currently open merge request occurrence derived
// from board/events.jsonl for an item and repository.
type OpenMerge struct {
	Item            string
	Repo            string
	FirstRequestSeq int64
	At              time.Time // timestamp of the first merge.requested in this open occurrence
	Commit          string    // commit hash of the most recent merge.requested in this open occurrence
	Against         string    // against hash of the most recent merge.requested in this open occurrence
}

// OpenMerges derives all currently open merge requests from events and folded
// board state, preserving item order, then first request sequence ascending,
// then repository name ascending.
func OpenMerges(events []board.Event, state *board.State) []OpenMerge {
	if state == nil {
		return nil
	}
	lastAssigned := make(map[string]int64)
	for _, e := range events {
		if e.Type == "item.assigned" && e.Item != nil {
			if e.Seq > lastAssigned[*e.Item] {
				lastAssigned[*e.Item] = e.Seq
			}
		}
	}

	var out []OpenMerge
	for _, item := range state.Items {
		if item == nil || item.Dropped {
			continue
		}
		cutoff := lastAssigned[item.ID]
		byRepo := make(map[string]OpenMerge)
		for _, m := range item.Merges {
			if m.Seq <= cutoff {
				continue
			}
			if m.Done {
				delete(byRepo, m.Repo)
				continue
			}
			if existing, exists := byRepo[m.Repo]; exists {
				existing.Commit = m.Commit
				existing.Against = m.Against
				byRepo[m.Repo] = existing
				continue
			}
			at, _ := ParseTime(m.At)
			byRepo[m.Repo] = OpenMerge{
				Item:            item.ID,
				Repo:            m.Repo,
				FirstRequestSeq: m.Seq,
				At:              at,
				Commit:          m.Commit,
				Against:         m.Against,
			}
		}
		if len(byRepo) == 0 {
			continue
		}
		itemMerges := make([]OpenMerge, 0, len(byRepo))
		for _, om := range byRepo {
			itemMerges = append(itemMerges, om)
		}
		sort.Slice(itemMerges, func(i, j int) bool {
			if itemMerges[i].FirstRequestSeq != itemMerges[j].FirstRequestSeq {
				return itemMerges[i].FirstRequestSeq < itemMerges[j].FirstRequestSeq
			}
			return itemMerges[i].Repo < itemMerges[j].Repo
		})
		out = append(out, itemMerges...)
	}
	return out
}
