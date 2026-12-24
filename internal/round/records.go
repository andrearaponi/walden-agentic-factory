package round

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The folder of the active choice, below state/, and its one file.
const (
	ChoiceDir  = "telemetry-choice"
	ChoiceFile = "active.json"

	choiceVersion = 1
)

// ChoiceState says what a round knows of its stored choice.
type ChoiceState int

const (
	// ChoiceNeverStored: no start of this version stored a choice.
	ChoiceNeverStored ChoiceState = iota
	// ChoiceStored: the file was read.
	ChoiceStored
	// ChoiceUnreadable: something is there and cannot be read.
	ChoiceUnreadable
)

// StoredParts is the content of the file of the active choice.
type StoredParts struct {
	// Confirmed is the choice of the last start that succeeded.
	Confirmed *Choice `json:"confirmed,omitempty"`
	// Before is what the confirmed choice replaced, one level only.
	Before *BeforeParts `json:"before,omitempty"`
	// Limit is the lesser of the choices that earlier starts left without
	// success.
	Limit *Choice `json:"limit,omitempty"`
	// Tentative is the choice of a start that has not succeeded.
	Tentative *TentativeChoice `json:"tentative,omitempty"`
}

// BeforeParts is the confirmed choice and the limit that stood before.
type BeforeParts struct {
	Confirmed *Choice `json:"confirmed,omitempty"`
	Limit     *Choice `json:"limit,omitempty"`
}

// TentativeChoice is a stored choice with what was there when its start
// stored it.
type TentativeChoice struct {
	Choice     Choice   `json:"choice"`
	File       string   `json:"file"`
	Launches   []string `json:"launches,omitempty"`
	ServicePID int      `json:"service_pid,omitempty"`
}

// Active is the stored choice of a round.
type Active struct {
	State ChoiceState
	// Cause says why the choice cannot be read.
	Cause string
	Parts StoredParts
}

// Records is one reading of what a round records about its telemetry.
type Records struct {
	Plan PlanAnswer
	// Recorded holds the settings that have a line in factory.env, with the
	// value of the last line of each, also when it is empty.
	Recorded map[string]string
	Active   Active
	// LogDoubt is true when the event log says closed or cannot be read. The
	// log is opened only for a start, or when this can change what may be sent.
	LogDoubt bool
}

// Records reads each record of the round once. It has no other effect.
func (f *Folder) Records(forStart bool) Records {
	records := Records{
		Plan:     ReadPlanAnswer(f.Dir),
		Recorded: f.recordedSettings(),
		Active:   ReadActiveChoice(f.Dir),
	}
	if forStart || records.Active.logCanMatter() {
		snapshot, err := f.ReadLog()
		records.LogDoubt = err != nil || len(snapshot.Report.Problems) > 0 || snapshot.State.Status == "closed"
	}
	return records
}

// logCanMatter reports whether what stood before could lower an answer.
func (a Active) logCanMatter() bool {
	if a.State != ChoiceStored || a.Parts.Before == nil {
		return false
	}
	before, confirmed := a.Parts.Before, a.Parts.Confirmed
	if confirmed == nil {
		return before.Confirmed != nil || before.Limit != nil
	}
	// With nothing confirmed before, a worker's command keeps the limit of its
	// own settings, which can be less than any choice that is on.
	if before.Confirmed == nil && confirmed.On {
		return true
	}
	for _, part := range []*Choice{before.Confirmed, before.Limit} {
		if part != nil && confirmed.Widens(*part) {
			return true
		}
	}
	return false
}

// recordedSettings returns the telemetry settings that have a line in
// factory.env. A file that cannot be read records nothing.
func (f *Folder) recordedSettings() map[string]string {
	recorded := map[string]string{}
	path := filepath.Join(f.Dir, "factory.env")
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return recorded
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return recorded
	}
	for _, line := range strings.Split(string(content), "\n") {
		line = strings.TrimLeft(line, " \t")
		for _, name := range OTelSettingNames() {
			if rest, found := strings.CutPrefix(line, name+"="); found {
				recorded[name] = unquote(rest)
			}
		}
	}
	return recorded
}

// ReadActiveChoice reads the stored choice of a factory folder.
func ReadActiveChoice(factoryDir string) Active {
	active, _ := readActiveChoice(factoryDir)
	return active
}

// readActiveChoice reads the stored choice and returns the content of its file
// too, when it has one that can be read.
func readActiveChoice(factoryDir string) (Active, []byte) {
	unreadable := func(cause string) (Active, []byte) {
		return Active{State: ChoiceUnreadable, Cause: cause}, nil
	}
	dir := filepath.Join(factoryDir, "state", ChoiceDir)
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return Active{State: ChoiceNeverStored}, nil
	}
	if err == nil && info.Mode()&fs.ModeSymlink != 0 {
		info, err = os.Stat(dir)
	}
	if err != nil {
		return unreadable(causeOf(err))
	}
	if !info.IsDir() {
		return unreadable(ChoiceDir + " is not a folder")
	}

	path := filepath.Join(dir, ChoiceFile)
	info, err = os.Lstat(path)
	if err != nil {
		return unreadable(causeOf(err))
	}
	if !info.Mode().IsRegular() {
		return unreadable("not a regular file")
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return unreadable(causeOf(err))
	}
	parts, err := DecodeStoredParts(content)
	if err != nil {
		return unreadable(err.Error())
	}
	return Active{State: ChoiceStored, Parts: parts}, content
}

// causeOf is the cause of a file error without the path of the file.
func causeOf(err error) string {
	var pathError *fs.PathError
	if errors.As(err, &pathError) {
		return pathError.Err.Error()
	}
	var linkError *os.LinkError
	if errors.As(err, &linkError) {
		return linkError.Err.Error()
	}
	return err.Error()
}

type storedFile struct {
	Version int `json:"version"`
	StoredParts
}

// Encode returns the content of the file for these parts. It ends with the
// closing brace, so no shorter piece of it is a valid file.
func (p StoredParts) Encode() ([]byte, error) {
	return json.Marshal(storedFile{Version: choiceVersion, StoredParts: p})
}

// DecodeStoredParts reads the content of the file of the active choice. It
// takes one object with known fields and nothing after it.
func DecodeStoredParts(content []byte) (StoredParts, error) {
	var file storedFile
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return StoredParts{}, errors.New("it is damaged")
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return StoredParts{}, errors.New("it has text after its object")
	}
	if file.Version != choiceVersion {
		return StoredParts{}, fmt.Errorf("its version, %d, is not known", file.Version)
	}

	choices := []*Choice{file.Confirmed, file.Limit}
	if file.Before != nil {
		choices = append(choices, file.Before.Confirmed, file.Before.Limit)
	}
	if file.Tentative != nil {
		if file.Tentative.File == "" {
			return StoredParts{}, errors.New("its tentative choice names no start")
		}
		choices = append(choices, &file.Tentative.Choice)
	}
	for _, choice := range choices {
		if choice != nil && !choice.wellFormed() {
			return StoredParts{}, errors.New("it has a choice that is not recognised")
		}
	}
	return file.StoredParts, nil
}

func (c Choice) wellFormed() bool {
	for _, source := range []string{c.Sources.On, c.Sources.Collector, c.Sources.Capture} {
		switch source {
		case "", SourceEnvironment, SourceFile, SourceDefault:
		default:
			return false
		}
	}
	if !c.On {
		return c.Collector == "" && c.Capture == ""
	}
	return c.Collector != "" && c.Collector == CollectorOf(c.Collector) &&
		(c.Capture == CaptureMetadata || c.Capture == CaptureFull)
}
