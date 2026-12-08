package board

// The checks of one event on its own: its actor, item, data and text.

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// maxBytes is the most that the text, or the data, of an event may take.
const maxBytes = 65536

var (
	nameForm    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`) // agent names and item ids
	hashForm    = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
	treeForm    = regexp.MustCompile(`^[0-9a-f]{40}$`)
	integerForm = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)
)

// decodeData reads the data of an event, keeping every number as written. No
// data is an empty object.
func decodeData(raw json.RawMessage) (map[string]any, error) {
	if len(raw) == 0 {
		return map[string]any{}, nil
	}
	// encoding/json would turn an invalid byte into U+FFFD without a word.
	if !utf8.Valid(raw) {
		return nil, refuse("data", "not valid UTF-8")
	}
	text := string(raw)
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, refuse("data", "not a JSON object: %v", err)
	}
	data, ok := value.(map[string]any)
	if !ok || strings.TrimSpace(text[dec.InputOffset():]) != "" {
		return nil, refuse("data", "not one JSON object")
	}
	if key, found := duplicateKey(text); found {
		return nil, refuse("data", "the key %q appears twice", key)
	}
	return data, nil
}

// duplicateKey returns the first key that some object of a valid JSON text
// holds twice. encoding/json keeps the last one without a word.
func duplicateKey(text string) (string, bool) {
	type frame struct {
		keys    map[string]bool // nil for an array
		wantKey bool
	}
	var open []*frame
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	for {
		token, err := dec.Token()
		if err != nil {
			return "", false
		}
		switch token {
		case json.Delim('{'):
			open = append(open, &frame{keys: map[string]bool{}, wantKey: true})
			continue
		case json.Delim('['):
			open = append(open, &frame{})
			continue
		case json.Delim('}'), json.Delim(']'):
			open = open[:len(open)-1]
			if len(open) > 0 && open[len(open)-1].keys != nil {
				open[len(open)-1].wantKey = true
			}
			continue
		}
		if len(open) == 0 {
			continue
		}
		top := open[len(open)-1]
		if top.keys == nil {
			continue
		}
		if key, isString := token.(string); top.wantKey && isString {
			if top.keys[key] {
				return key, true
			}
			top.keys[key] = true
			top.wantKey = false
		} else {
			top.wantKey = true
		}
	}
}

// checkShape checks an event on its own. written says that the event is
// complete, with the values that the binary sets.
func checkShape(e Event, data map[string]any, rule typeRule, written bool) error {
	if !nameForm.MatchString(e.Actor) {
		return refuse("actor", "%q is not an agent name, assistant, operator or factory", e.Actor)
	}
	if e.Item != nil && !nameForm.MatchString(*e.Item) {
		return refuse("item", "%q is not an item id", *e.Item)
	}
	if err := checkData(e.Type, data, rule, written); err != nil {
		return err
	}
	if err := checkItem(e, data, rule); err != nil {
		return err
	}
	if len(e.Text) > maxBytes {
		return refuse("text", "longer than %d bytes", maxBytes)
	}
	if !utf8.ValidString(e.Text) {
		return refuse("text", "not valid UTF-8")
	}
	return nil
}

func checkSize(data json.RawMessage) error {
	if len(data) > maxBytes {
		return refuse("data", "takes more than %d bytes", maxBytes)
	}
	return nil
}

func checkItem(e Event, data map[string]any, rule typeRule) error {
	switch rule.item {
	case itemNone:
		if e.Item != nil {
			return refuse("item", "a %s has no item", e.Type)
		}
	case itemRequired, itemNew:
		if e.Item == nil {
			return refuse("item", "a %s needs an item", e.Type)
		}
	case itemRequiredOrRound:
		// A step event says its step, which decides. A review round or a
		// finding with no item belongs to the review of the integration.
		name, ok := data["step"].(string)
		if !ok {
			return nil
		}
		round := stepNamed(name).round
		if round && e.Item != nil {
			return refuse("item", "%q is a step of the round and has no item", name)
		}
		if !round && e.Item == nil {
			return refuse("item", "a %s of step %q needs an item", e.Type, name)
		}
	}
	return nil
}

func checkData(typ string, data map[string]any, rule typeRule, written bool) error {
	listed := map[string]bool{}
	for _, f := range rule.fields {
		listed[f.name] = true
		path := "data." + f.name
		value, present := data[f.name]
		if !present {
			if f.optional || (f.bySystem && !written) {
				continue
			}
			return refuse(path, "a %s needs it", typ)
		}
		if err := checkValue(path, value, f, written); err != nil {
			return err
		}
	}
	if name, found := unlisted(data, listed); found {
		return refuse("data."+name, "a %s has no such field", typ)
	}
	return nil
}

// unlisted returns the first key, in order, that is not listed.
func unlisted(object map[string]any, listed map[string]bool) (string, bool) {
	var extra []string
	for key := range object {
		if !listed[key] {
			extra = append(extra, key)
		}
	}
	if len(extra) == 0 {
		return "", false
	}
	sort.Strings(extra)
	return extra[0], true
}

func checkValue(path string, value any, f field, written bool) error {
	switch f.kind {
	case kindString:
		s, ok := value.(string)
		if !ok {
			return refuse(path, "not a string")
		}
		if s == "" && !f.optional {
			return refuse(path, "empty")
		}
	case kindUint, kindInt:
		n, ok := integer(value)
		if !ok || (f.kind == kindUint && n < 0) {
			if f.kind == kindUint {
				return refuse(path, "not an integer of 0 or more")
			}
			return refuse(path, "not an integer")
		}
		if len(f.values) > 0 && !oneOf(strconv.FormatInt(n, 10), f.values) {
			return refuse(path, "not %s", strings.Join(f.values, " or "))
		}
	case kindBool:
		if _, ok := value.(bool); !ok {
			return refuse(path, "not true or false")
		}
	case kindCommits:
		return checkCommits(path, value)
	case kindHash:
		if s, ok := value.(string); !ok || !hashForm.MatchString(s) {
			return refuse(path, "not a commit hash: 7 to 40 lowercase hexadecimal characters")
		}
	case kindTree:
		if s, ok := value.(string); !ok || !treeForm.MatchString(s) {
			return refuse(path, "not a hash of 40 lowercase hexadecimal characters")
		}
	case kindEnum:
		if s, ok := value.(string); !ok || !oneOf(s, f.values) {
			return refuse(path, "not one of %s", strings.Join(f.values, ", "))
		}
	case kindAgent:
		if s, ok := value.(string); !ok || !nameForm.MatchString(s) {
			return refuse(path, "not an agent name")
		}
	case kindStrings:
		list, ok := value.([]any)
		if !ok {
			return refuse(path, "not a list of strings")
		}
		for _, element := range list {
			if _, ok := element.(string); !ok {
				return refuse(path, "not a list of strings")
			}
		}
	case kindWorktrees:
		return checkWorktrees(path, value)
	case kindFindings:
		return checkFindings(path, value, written)
	case kindCounts:
		return checkObject(path, value, []field{
			req("blocker", kindUint), req("major", kindUint), req("minor", kindUint), req("nit", kindUint),
		}, written)
	}
	return nil
}

func checkCommits(path string, value any) error {
	commits, ok := value.(map[string]any)
	if !ok || len(commits) == 0 {
		return refuse(path, "not a map of repository names to commit hashes with at least one")
	}
	repos := make([]string, 0, len(commits))
	for repo := range commits {
		repos = append(repos, repo)
	}
	sort.Strings(repos)
	for _, repo := range repos {
		if s, ok := commits[repo].(string); repo == "" || !ok || !hashForm.MatchString(s) {
			return refuse(path, "%q is not given a commit hash: 7 to 40 lowercase hexadecimal characters", repo)
		}
	}
	return nil
}

func checkWorktrees(path string, value any) error {
	list, ok := value.([]any)
	if !ok || len(list) == 0 {
		return refuse(path, "not a list with at least one worktree")
	}
	fields := []field{req("repo", kindString), req("path", kindString), req("branch", kindString), req("base", kindString)}
	for i, element := range list {
		if err := checkObject(fmt.Sprintf("%s[%d]", path, i), element, fields, false); err != nil {
			return err
		}
	}
	return nil
}

func checkFindings(path string, value any, written bool) error {
	list, ok := value.([]any)
	if !ok {
		return refuse(path, "not a list of findings")
	}
	fields := []field{
		req("severity", kindEnum, severities...), req("owner", kindAgent), req("place", kindString),
		req("title", kindString), opt("detail", kindString), system("id", kindString),
	}
	for i, element := range list {
		if err := checkObject(fmt.Sprintf("%s[%d]", path, i), element, fields, written); err != nil {
			return err
		}
	}
	return nil
}

func checkObject(path string, value any, fields []field, written bool) error {
	object, ok := value.(map[string]any)
	if !ok {
		return refuse(path, "not an object")
	}
	listed := map[string]bool{}
	for _, f := range fields {
		listed[f.name] = true
		at := path + "." + f.name
		element, present := object[f.name]
		if !present {
			if f.optional || (f.bySystem && !written) {
				continue
			}
			return refuse(at, "missing")
		}
		if err := checkValue(at, element, f, written); err != nil {
			return err
		}
	}
	if name, found := unlisted(object, listed); found {
		return refuse(path+"."+name, "no such field")
	}
	return nil
}

// integer reads a number that is written as an integer: 1.0 and 1e3 are not.
func integer(value any) (int64, bool) {
	number, ok := value.(json.Number)
	if !ok || !integerForm.MatchString(number.String()) {
		return 0, false
	}
	n, err := strconv.ParseInt(number.String(), 10, 64)
	return n, err == nil
}

func oneOf(s string, values []string) bool {
	for _, v := range values {
		if s == v {
			return true
		}
	}
	return false
}
