package sessions

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

// A pass takes one local snapshot. Nothing in a historical export should
// depend on which program, if any, currently owns a terminal name in Core.
type launches struct {
	prefix    string
	byName    map[string][]round.Interval
	byAddress map[string]round.Interval
}

func (c *Context) readLaunches(cfg *telemetry.Config) {
	c.factory, c.realFactory = cfg.Factory, cfg.RealFactory
	if _, err := os.Lstat(filepath.Join(cfg.Factory, "state", "terminals.json")); errors.Is(err, fs.ErrNotExist) {
		c.Panes = ReadPanes(cfg.Factory)
		return
	}
	// Even an unreadable Core register rules out legacy name-only matching.
	index := &launches{byName: map[string][]round.Interval{}, byAddress: map[string]round.Interval{}}
	c.launches = index
	f := &round.Folder{Dir: cfg.Factory, RealDir: cfg.RealFactory}
	r, err := f.Terminals()
	if err != nil || r == nil {
		return
	}
	index.prefix = f.Setting("AGENT_PREFIX")
	add := func(l round.Interval) {
		index.byName[l.Name] = append(index.byName[l.Name], l)
		index.byAddress[l.Address] = l
	}
	for _, l := range r.Past {
		add(l)
	}
	for name, l := range r.Members {
		if l.Phase != round.Ready {
			continue
		}
		add(round.Interval{Name: name, LaunchID: l.ID, Address: l.Address, Kind: l.Kind, Role: l.Role, CreatedMS: l.CreatedMS})
	}
}

// Timestamps in the register have millisecond precision. A call spanning
// a gap, two launches or a shared boundary is not uniquely attributable.
func (idx *launches) resolve(target string, start, end uint64, short bool) (round.Interval, bool) {
	lo, hi := start/1_000_000, end/1_000_000
	var found round.Interval
	consider := func(l round.Interval) bool {
		if l.CreatedMS > hi || l.FinishedMS != 0 && l.FinishedMS < lo {
			return true
		}
		if found.LaunchID != "" || l.CreatedMS > lo || l.FinishedMS != 0 && l.FinishedMS < hi {
			return false
		}
		found = l
		return true
	}
	if l, ok := idx.byAddress[target]; ok && !short {
		if !consider(l) {
			return round.Interval{}, false
		}
	} else {
		for _, l := range idx.byName[target] {
			if !consider(l) {
				return round.Interval{}, false
			}
		}
		if short && idx.prefix != "" && !strings.HasPrefix(target, idx.prefix) {
			for _, l := range idx.byName[idx.prefix+target] {
				if !consider(l) {
					return round.Interval{}, false
				}
			}
		}
	}
	return found, found.LaunchID != ""
}

// Keep the local cursor tuple shape without persisting the launch marker
// in a tool span or its attributes.
func launchKey(l round.Interval) string { return "hc:" + telemetry.SHA(l.LaunchID, 32) }

func (c *Context) dispatchKey(run DispatchRun, start, end uint64) string {
	kind, target, qualified := strings.Cut(run.Agent, ":")
	if c.launches == nil {
		if qualified {
			return ""
		}
		return run.Agent
	}
	if !qualified || (kind != "hc" && kind != "factory") {
		return ""
	}
	l, ok := c.launches.resolve(target, start, end, kind == "factory")
	if !ok {
		return ""
	}
	return launchKey(l)
}

func (r *Reader) receivingLaunch() (round.Interval, bool) {
	if r.Ctx.launches == nil {
		return round.Interval{}, false
	}
	first, ok := ParseDecimal(r.S.First)
	if !ok {
		return round.Interval{}, false
	}
	at, ok := RatToNanos(first)
	if !ok {
		return round.Interval{}, false
	}
	l, ok := r.Ctx.launches.resolve(r.S.agentString(), at, at, false)
	return l, ok && l.Kind == r.Kind && l.Name == r.S.agentString()
}
