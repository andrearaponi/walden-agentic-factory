package board

// State is the state of a round, as its events give it. Only Apply changes it.
type State struct {
	Format  int    `json:"format"`
	Round   string `json:"round"`
	Version string `json:"version"`
	LastSeq int64  `json:"last_seq"`
	LastAt  string `json:"last_at"`
	Status  string `json:"status"` // open, held, closed
	// Items are in the order in which they were added.
	Items []*Item `json:"items"`
	// RoundSteps holds the scopes with no item: integration, test and verify.
	RoundSteps map[string]*Track `json:"round_steps"`
	Questions  []*Question       `json:"questions"`
	Decisions  []Decision        `json:"decisions"`

	items  map[string]*Item
	events map[int64]referable // the applied events, by seq
}

// referable is what a later check asks of an event that a ref names.
type referable struct {
	typ, item, on string
	round         int
}

// Track is what a scope has: an item, or a round step.
type Track struct {
	Step     *Step      `json:"step"`      // the open step, or nil
	LastDone *Done      `json:"last_done"` // closed by step.done, or by review.round for a review step
	Rounds   []Round    `json:"rounds"`
	Findings []*Finding `json:"findings"`
}

// Item is a work item of the round.
type Item struct {
	ID        string     `json:"id"`
	Title     string     `json:"title"`
	Kind      string     `json:"kind"`
	Feature   string     `json:"feature"`
	Source    string     `json:"source"`
	Scope     string     `json:"scope"`
	Worktrees []Worktree `json:"worktrees"`
	Phase     string     `json:"phase"`
	Track
	Approvals []Approval `json:"approvals"`
	Merges    []Merge    `json:"merges"` // requested and done, in log order
	Dropped   bool       `json:"dropped"`

	mergeRequested bool // since the last assignment
}

// Worktree is one worktree of an item.
type Worktree struct {
	Repo   string `json:"repo"`
	Path   string `json:"path"`
	Branch string `json:"branch"`
	Base   string `json:"base"`
}

// Step is an open step.
type Step struct {
	Step   string `json:"step"`
	On     string `json:"on"`
	Holder string `json:"holder"`
	Seq    int64  `json:"seq"`
	At     string `json:"at"`
	Status string `json:"status"` // working, blocked, paused
}

// Done is a step that was closed.
type Done struct {
	Step    string            `json:"step"`
	Actor   string            `json:"actor"`
	Commits map[string]string `json:"commits"`
	Seq     int64             `json:"seq"`
	At      string            `json:"at"`
}

// Round is a review round.
type Round struct {
	Seq     int64             `json:"seq"`
	Round   int               `json:"round"`
	Delta   bool              `json:"delta"`
	On      string            `json:"on"`
	Commits map[string]string `json:"commits"`
	Counts  Counts            `json:"counts"`
	At      string            `json:"at"`
}

// Counts is the number of findings of a round of each severity.
type Counts struct {
	Blocker int `json:"blocker"`
	Major   int `json:"major"`
	Minor   int `json:"minor"`
	Nit     int `json:"nit"`
}

// Finding is one finding of a review.
type Finding struct {
	ID       string `json:"id"`
	Round    int    `json:"round"`
	Severity string `json:"severity"`
	Owner    string `json:"owner"`
	Place    string `json:"place"`
	Title    string `json:"title"`
	Detail   string `json:"detail"`
	State    string `json:"state"`     // open, closed, left
	ClosedBy int64  `json:"closed_by"` // the seq that closed it
	Reason   string `json:"reason"`    // why it was left
}

// Question is a question, and its answer once it has one.
type Question struct {
	Number      int      `json:"number"`
	Item        string   `json:"item"`
	Audience    string   `json:"audience"`
	Blocking    bool     `json:"blocking"`
	Question    string   `json:"question"`
	Options     []string `json:"options"`
	Recommended string   `json:"recommended"`
	Reason      string   `json:"reason"`
	Risk        string   `json:"risk"`
	Waiting     string   `json:"waiting"`
	Default     string   `json:"default"`
	Asked       string   `json:"asked"` // when
	Answer      string   `json:"answer"`
	By          string   `json:"by"`       // who decided
	Carrier     string   `json:"carrier"`  // who wrote the answer
	Answered    string   `json:"answered"` // when; empty while open
	Changed     bool     `json:"changed"`
}

// Decision is a decision, or the answer to a question.
type Decision struct {
	At       string `json:"at"`
	By       string `json:"by"`
	Question int    `json:"question"` // 0 when no question was asked
	Text     string `json:"text"`
}

// Approval is an approval of a phase of an item.
type Approval struct {
	Seq     int64             `json:"seq"`
	At      string            `json:"at"`
	Feature string            `json:"feature"`
	Phase   string            `json:"phase"`
	Commits map[string]string `json:"commits"`
	Walden  string            `json:"walden"`
	Ref     int64             `json:"ref"` // the review round it rests on, or 0
}

// Merge is a merge that was asked for, or done.
type Merge struct {
	Seq         int64    `json:"seq"`
	At          string   `json:"at"`
	Done        bool     `json:"done"`
	Repo        string   `json:"repo"`
	Branch      string   `json:"branch"`
	Commit      string   `json:"commit"`
	Against     string   `json:"against"`
	Tree        string   `json:"tree"`
	Conflicts   []string `json:"conflicts"`
	AsPredicted bool     `json:"as_predicted"`
}

const (
	statusOpen   = "open"
	statusHeld   = "held"
	statusClosed = "closed"

	stepWorking = "working"
	stepBlocked = "blocked"
	stepPaused  = "paused"

	findingOpen   = "open"
	findingClosed = "closed"
	findingLeft   = "left"
)

// track returns the scope of an event: the item's, or the round step's. It is
// nil when the item does not exist or the round step was never assigned.
func (s *State) track(item *string, roundStep string) *Track {
	if item == nil {
		return s.RoundSteps[roundStep]
	}
	if it := s.items[*item]; it != nil {
		return &it.Track
	}
	return nil
}

func (t *Track) finding(id string) *Finding {
	if t == nil {
		return nil
	}
	for _, f := range t.Findings {
		if f.ID == id {
			return f
		}
	}
	return nil
}
