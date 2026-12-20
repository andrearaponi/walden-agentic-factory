package round

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"unicode/utf8"
)

const registerFile = "terminals.json"

// LaunchPhase records startup progress, never the program's live status.
type LaunchPhase string

const (
	Reserved LaunchPhase = "reserved"
	Bound    LaunchPhase = "bound"
	Ready    LaunchPhase = "ready"
)

// Register is local to one round at one canonical path on one Core. A
// reservation survives a lost launch reply. Never dispatch from Past.
type Register struct {
	Version int               `json:"version"`
	RoundID string            `json:"round_id"`
	Root    string            `json:"root"`
	CoreID  string            `json:"core_id"`
	Members map[string]Launch `json:"members"`
	Past    []Interval        `json:"past"`
}

// Launch names one attempt. Address, PID, and times are absent until bound.
type Launch struct {
	ID         string      `json:"launch"`
	Role       string      `json:"role"`
	Kind       string      `json:"kind"`
	Program    string      `json:"program"`
	Phase      LaunchPhase `json:"phase"`
	Address    string      `json:"address,omitempty"`
	PID        uint32      `json:"pid,omitempty"`
	CreatedMS  uint64      `json:"created_ms,omitempty"`
	VerifiedMS uint64      `json:"verified_ms,omitempty"`
}

// Interval is the historical attribution left after retirement.
type Interval struct {
	Name       string `json:"name"`
	LaunchID   string `json:"launch"`
	Role       string `json:"role"`
	Kind       string `json:"kind"`
	Address    string `json:"address"`
	CreatedMS  uint64 `json:"created_ms"`
	FinishedMS uint64 `json:"finished_ms"`
}

func randomID() (string, error) {
	var b [16]byte
	_, err := rand.Read(b[:])
	return hex.EncodeToString(b[:]), err
}

// Reserve allocates a fresh identity without replacing a previous attempt.
// Save the register successfully before submitting the program to Core.
func (r *Register) Reserve(name, role, kind, program string) (Launch, error) {
	if r == nil || r.Members == nil {
		return Launch{}, errors.New("uninitialized terminal register")
	}
	if _, exists := r.Members[name]; exists {
		return Launch{}, fmt.Errorf("%s already has a launch", name)
	}
	id, err := randomID()
	if err != nil {
		return Launch{}, err
	}
	l := Launch{ID: id, Role: role, Kind: kind, Program: program, Phase: Reserved}
	if err := l.validate(name); err != nil {
		return Launch{}, err
	}
	r.Members[name] = l
	return l, nil
}

// Retire requires a confirmed end. Use the last known ownership time when
// the finished record has expired. A reservation has no known interval.
func (r *Register) Retire(name string, finishedMS uint64) error {
	l, ok := r.Members[name]
	if !ok || l.Phase == Reserved {
		return fmt.Errorf("no bound launch for %s", name)
	}
	if finishedMS == 0 {
		finishedMS = l.VerifiedMS
	}
	if finishedMS < l.CreatedMS {
		return errors.New("terminal finish precedes launch")
	}
	r.Past = append(r.Past, Interval{
		Name: name, LaunchID: l.ID, Role: l.Role, Kind: l.Kind,
		Address: l.Address, CreatedMS: l.CreatedMS, FinishedMS: finishedMS,
	})
	delete(r.Members, name)
	return nil
}

// ReadyMember joins an enabled team row to a successfully published launch.
// A bound program can be inspected, but it cannot take assignments yet.
func (r *Register) ReadyMember(m TeamMember) bool {
	if r == nil {
		return false
	}
	l, ok := r.Members[m.Name]
	return ok && l.Phase == Ready && l.Role == m.Role && l.Kind == m.Kind
}

// Worker is a local attribution lookup, not a substitute for live caller
// verification. A name or a terminal address alone is insufficient.
func (r *Register) Worker(address, launchID string) (string, bool) {
	if r == nil || address == "" || launchID == "" {
		return "", false
	}
	for name, l := range r.Members {
		if l.Phase == Ready && l.Address == address && l.ID == launchID {
			return name, true
		}
	}
	return "", false
}

var (
	launchIDRE = regexp.MustCompile(`^[0-9a-f]{32}$`)
	memberRE   = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	addressRE  = regexp.MustCompile(`^t[1-9][0-9bcdfghjkmnpqrstvwxyz]*$`)
)

// AddressShaped follows Core generation 1's reserved base-30 spelling.
func AddressShaped(name string) bool { return addressRE.MatchString(name) }

func validLaunchID(name, id, role, kind string) bool {
	return memberRE.MatchString(name) && !AddressShaped(name) && launchIDRE.MatchString(id) &&
		strings.TrimSpace(role) != "" && strings.TrimSpace(kind) != ""
}

func (l Launch) validate(name string) error {
	if !validLaunchID(name, l.ID, l.Role, l.Kind) || !filepath.IsAbs(l.Program) {
		return errors.New("invalid launch identity")
	}
	switch l.Phase {
	case Reserved:
		if l.Address != "" || l.PID != 0 || l.CreatedMS != 0 || l.VerifiedMS != 0 {
			return errors.New("reservation contains a binding")
		}
	case Bound, Ready:
		if !AddressShaped(l.Address) || l.PID == 0 || l.CreatedMS == 0 || l.VerifiedMS < l.CreatedMS {
			return errors.New("incomplete terminal binding")
		}
	default:
		return errors.New("invalid launch phase")
	}
	return nil
}

func (r *Register) validate(root string) error {
	if r == nil || r.Version != 1 || !launchIDRE.MatchString(r.RoundID) || strings.TrimSpace(r.CoreID) == "" || r.Members == nil || r.Past == nil {
		return errors.New("invalid or unsupported terminal register")
	}
	if r.Root != root {
		return errors.New("terminal register belongs to a different folder")
	}
	seen := map[string]bool{}
	claim := func(id, address string) error {
		if seen[id] || (address != "" && seen[address]) {
			return errors.New("duplicate launch ID or address")
		}
		seen[id] = true
		if address != "" {
			seen[address] = true
		}
		return nil
	}
	for name, l := range r.Members {
		if err := l.validate(name); err != nil {
			return err
		}
		if err := claim(l.ID, l.Address); err != nil {
			return err
		}
	}
	for _, p := range r.Past {
		if !validLaunchID(p.Name, p.LaunchID, p.Role, p.Kind) || !AddressShaped(p.Address) ||
			p.CreatedMS == 0 || p.FinishedMS < p.CreatedMS {
			return errors.New("invalid retired launch")
		}
		if err := claim(p.LaunchID, p.Address); err != nil {
			return err
		}
	}
	return nil
}

// encoding/json normally accepts duplicate keys, case aliases, and null
// in scalar fields. In version 1 every key has the same allowed spelling
// as a member name, and every scalar must be nonempty when present.
func checkRegisterJSON(d *json.Decoder) error {
	t, err := d.Token()
	if err != nil {
		return err
	}
	switch t {
	case json.Delim('{'):
		seen := map[string]bool{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return err
			}
			k, ok := key.(string)
			if !ok || !memberRE.MatchString(k) || seen[k] {
				return errors.New("invalid or duplicate register key")
			}
			seen[k] = true
			if err := checkRegisterJSON(d); err != nil {
				return err
			}
		}
	case json.Delim('['):
		for d.More() {
			if err := checkRegisterJSON(d); err != nil {
				return err
			}
		}
	case nil, "", float64(0):
		return errors.New("empty register field")
	default:
		return nil
	}
	_, err = d.Token()
	return err
}

// optionalStateFile distinguishes absence from unreadable or non-regular
// state, including dangling links. Never wait for data from a FIFO.
func optionalStateFile(dir, name string) ([]byte, error) {
	state := filepath.Join(dir, "state")
	info, err := os.Lstat(state)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("state is not a directory")
	}
	path := filepath.Join(state, name)
	info, err = os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("state/%s is not a regular file", name)
	}
	return os.ReadFile(path)
}

// CheckLegacy also works before init has created team.tsv or state/.
func CheckLegacy(dir string) error {
	data, err := optionalStateFile(dir, "panes.tsv")
	if err != nil {
		return fmt.Errorf("cannot verify state/panes.tsv: %w; finish the round with its original binary", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			return errors.New("state/panes.tsv contains TUI registrations; finish the round with its original binary")
		}
	}
	return nil
}

// Terminals returns nil, nil only for an absent register. A read never
// initializes a round, takes a lock, or contacts Core.
func (f *Folder) Terminals() (*Register, error) {
	if err := CheckLegacy(f.Dir); err != nil {
		return nil, err
	}
	data, err := optionalStateFile(f.Dir, registerFile)
	if err != nil || data == nil {
		return nil, err
	}
	if !utf8.Valid(data) || checkRegisterJSON(json.NewDecoder(bytes.NewReader(data))) != nil {
		return nil, errors.New("invalid JSON or duplicate key in state/terminals.json")
	}
	var r Register
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&r) != nil || d.Decode(new(any)) != io.EOF {
		return nil, errors.New("invalid state/terminals.json")
	}
	if err := r.validate(f.RealDir); err != nil {
		return nil, fmt.Errorf("state/terminals.json: %w", err)
	}
	return &r, nil
}

// LaunchLock locks the directory, not the replaceable register inode.
type LaunchLock struct {
	dir    *os.File
	folder Folder
}

func (f *Folder) LockLaunches() (*LaunchLock, error) {
	dir, err := os.Open(f.RealDir)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		dir.Close()
		return nil, fmt.Errorf("cannot lock round for a team change: %w", err)
	}
	return &LaunchLock{dir: dir, folder: *f}, nil
}

func (l *LaunchLock) Close() error { return l.dir.Close() }

// Load checks a pinned Core or initializes the first register in memory.
func (l *LaunchLock) Load(coreID string) (*Register, error) {
	if strings.TrimSpace(coreID) == "" {
		return nil, errors.New("missing Core identity")
	}
	r, err := l.folder.Terminals()
	if err != nil {
		return nil, err
	}
	if r != nil {
		if r.CoreID != coreID {
			return nil, errors.New("round belongs to a different Core")
		}
		return r, nil
	}
	id, err := randomID()
	if err != nil {
		return nil, err
	}
	return &Register{
		Version: 1, Root: l.folder.RealDir, RoundID: id, CoreID: coreID,
		Members: map[string]Launch{}, Past: []Interval{},
	}, nil
}

func (l *LaunchLock) Save(r *Register) error {
	return l.publish(r, (*os.File).Sync, os.Rename)
}

func (l *LaunchLock) publish(r *Register, syncFile func(*os.File) error, rename func(string, string) error) error {
	if _, err := l.dir.Stat(); err != nil {
		return err
	}
	if err := r.validate(l.folder.RealDir); err != nil {
		return err
	}
	old, err := l.folder.Terminals()
	if err != nil {
		return err
	}
	if old != nil && (r.CoreID != old.CoreID || r.RoundID != old.RoundID) {
		return errors.New("cannot replace the round or Core identity")
	}
	state := filepath.Join(l.folder.RealDir, "state")
	if err := os.MkdirAll(state, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(state, ".terminals-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = json.NewEncoder(tmp).Encode(r)
	if err == nil {
		err = syncFile(tmp)
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	dir, err := os.Open(state)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := rename(tmp.Name(), filepath.Join(state, registerFile)); err != nil {
		return err
	}
	if err := syncFile(dir); err != nil {
		return fmt.Errorf("terminal register published but directory sync failed: %w", err)
	}
	return nil
}
