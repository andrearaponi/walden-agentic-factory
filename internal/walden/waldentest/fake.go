// Package waldentest is a Walden for the tests. It behaves as Walden v0.16.1
// does where the commands can see it: an approval rewrites the front matter of
// the document and commits nothing, the status says what the front matter says,
// and an approved document is not approved again.
package waldentest

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/andrearaponi/walden-agentic-factory/internal/walden"
)

// Call is one call that the fake received.
type Call struct {
	Method  string // "status", "approve", "release-check", "validate", "version", or "lookpath"
	Dir     string
	Feature string
	Phase   string
	Binary  string
	CI      bool
}

// Result is a canned outcome for Fake.ReleaseCheck or Fake.Validate.
type Result struct {
	Out string
	OK  bool
	Err error
}

// Fake records every call. The zero value works on the documents of a
// worktree. Its maps take the folder of a worktree, except ReleaseChecks and
// Validations (keyed by feature, "" for --all) and Versions (keyed by binary,
// "" fallback).
type Fake struct {
	StatusFails   map[string]error  // the status of that worktree fails
	Silent        map[string]bool   // the status of that worktree never answers
	Omit          map[string]string // the status of that worktree lacks this document
	Refuses       map[string]error  // an approval in that worktree is refused
	Unavailable   bool              // LookPath/ReleaseCheck/Validate(binary=="") return ErrUnavailable
	PathBinary    string            // returned by LookPath when !Unavailable (default /usr/local/bin/walden)
	ReleaseChecks map[string]Result // keyed by feature ("" for --all)
	Validations   map[string]Result // keyed by feature
	Versions      map[string]string // keyed by binary ("" fallback)

	mu    sync.Mutex
	calls []Call
}

const approvedAt = "2026-12-07T12:00:00Z"

// Calls are the calls received, in order.
func (f *Fake) Calls() []Call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Call(nil), f.calls...)
}

// Approvals are the calls that asked for an approval.
func (f *Fake) Approvals() []Call {
	var approvals []Call
	for _, c := range f.Calls() {
		if c.Method == "approve" {
			approvals = append(approvals, c)
		}
	}
	return approvals
}

func (f *Fake) record(c Call) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, c)
}

func path(worktree, feature, name string) string {
	return filepath.Join(worktree, ".walden", "specs", feature, name)
}

// split cuts a document into the lines of its front matter and its body.
func split(content string) (front []string, body string) {
	rest, opened := strings.CutPrefix(content, "---\n")
	if !opened {
		return nil, content
	}
	head, body, closed := strings.Cut(rest, "\n---\n")
	if !closed {
		return nil, content
	}
	return strings.Split(head, "\n"), body
}

func value(front []string, key string) string {
	for _, line := range front {
		if rest, found := strings.CutPrefix(line, key+":"); found {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

func fingerprint(body string) string { return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(body))) }

// Status reads the three documents of the specification.
func (f *Fake) Status(ctx context.Context, worktree, feature string) ([]walden.Document, error) {
	f.record(Call{Method: "status", Dir: worktree, Feature: feature})
	if f.Silent[worktree] {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if err := f.StatusFails[worktree]; err != nil {
		return nil, err
	}
	var documents []walden.Document
	for _, name := range []string{"requirements.md", "design.md", "tasks.md"} {
		content, err := os.ReadFile(path(worktree, feature, name))
		if errors.Is(err, os.ErrNotExist) || name == f.Omit[worktree] {
			continue
		}
		if err != nil {
			return nil, err
		}
		front, body := split(string(content))
		d := walden.Document{Name: name, Status: value(front, "status"),
			ApprovedAt: value(front, "approved_at"), ApprovedFingerprint: value(front, "approved_fingerprint")}
		d.Fresh = d.Status == "approved" && d.ApprovedFingerprint == fingerprint(body)
		documents = append(documents, d)
	}
	return documents, nil
}

// Approve rewrites the front matter of the document of the phase.
func (f *Fake) Approve(ctx context.Context, worktree, feature, phase string) (string, error) {
	f.record(Call{Method: "approve", Dir: worktree, Feature: feature, Phase: phase})
	if err := f.Refuses[worktree]; err != nil {
		return "", err
	}
	name := path(worktree, feature, phase+".md")
	content, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	front, body := split(string(content))
	if value(front, "status") == "approved" {
		return "", fmt.Errorf("%s.md is already approved", phase)
	}
	set := map[string]string{"status": "approved", "approved_at": approvedAt, "last_modified": approvedAt,
		"approved_fingerprint": fingerprint(body)}
	for i, line := range front {
		key, _, _ := strings.Cut(line, ":")
		if v, found := set[key]; found {
			front[i] = key + ": " + v
		}
	}
	rewritten := "---\n" + strings.Join(front, "\n") + "\n---\n" + body
	if err := os.WriteFile(name, []byte(rewritten), 0o644); err != nil {
		return "", err
	}
	return "Summary: approved " + phase + " of " + feature + "\nExit code: 0\n", nil
}

// LookPath returns PathBinary (default /usr/local/bin/walden) or ErrUnavailable.
func (f *Fake) LookPath() (string, error) {
	f.record(Call{Method: "lookpath"})
	if f.Unavailable {
		return "", walden.ErrUnavailable
	}
	if f.PathBinary != "" {
		return f.PathBinary, nil
	}
	return "/usr/local/bin/walden", nil
}

// ReleaseCheck returns the canned Result for feature ("" for --all).
func (f *Fake) ReleaseCheck(ctx context.Context, worktree, feature string) (string, bool, error) {
	f.record(Call{Method: "release-check", Dir: worktree, Feature: feature})
	if f.Unavailable {
		return "", false, walden.ErrUnavailable
	}
	if res, ok := f.ReleaseChecks[feature]; ok {
		return res.Out, res.OK, res.Err
	}
	return "Summary: RELEASABLE\n", true, nil
}

// Validate returns the canned Result for feature with CI recorded true.
func (f *Fake) Validate(ctx context.Context, binary, worktree, feature string) (string, bool, error) {
	f.record(Call{Method: "validate", Dir: worktree, Feature: feature, Binary: binary, CI: true})
	if binary == "" && f.Unavailable {
		return "", false, walden.ErrUnavailable
	}
	if res, ok := f.Validations[feature]; ok {
		return res.Out, res.OK, res.Err
	}
	return `{"ok":true}`, true, nil
}

// Version returns the canned version line for binary, falling back to Versions[""] and default.
func (f *Fake) Version(ctx context.Context, binary string) (string, error) {
	f.record(Call{Method: "version", Binary: binary})
	if v, ok := f.Versions[binary]; ok {
		return v, nil
	}
	if v, ok := f.Versions[""]; ok {
		return v, nil
	}
	return "walden v0.16.1", nil
}
