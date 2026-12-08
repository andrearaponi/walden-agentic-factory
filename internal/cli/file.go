package cli

// The JSON file of a review round or of a question: the data of the event and,
// optionally, its text. It is read into a map, never into a struct, which would
// give a missing boolean or number its zero value.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// misfit is the refusal of a file that does not fit its type.
func (c *Context) misfit(command, format string, a ...any) error {
	return RefuseNext("factory "+command+" --help", "factory "+command+": "+format, a...)
}

// decodeFile reads the file of --file: the data and the text of the event.
func (c *Context) decodeFile(command string) (data map[string]any, text string, err error) {
	content, err := c.read(c.option("file"))
	if err != nil {
		return nil, "", err
	}
	if !utf8.Valid(content) {
		return nil, "", c.misfit(command, "the file is not valid UTF-8")
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		offset := int64(len(content))
		var syntax *json.SyntaxError
		if errors.As(err, &syntax) {
			offset = syntax.Offset
		}
		line, column := position(content, offset)
		return nil, "", c.misfit(command, "line %d, column %d: not valid JSON: %v", line, column, err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		line, column := position(content, decoder.InputOffset())
		return nil, "", c.misfit(command, "line %d, column %d: more than one JSON value", line, column)
	}
	data, ok := value.(map[string]any)
	if !ok {
		return nil, "", c.misfit(command, "the file is not a JSON object")
	}
	if key, twice := board.DuplicateKey(string(content)); twice {
		return nil, "", c.misfit(command, "%s: given twice", key)
	}
	if given, found := data["text"]; found {
		if text, ok = given.(string); !ok {
			return nil, "", c.misfit(command, "text: not a string")
		}
		delete(data, "text")
	}
	return data, text, nil
}

// position is the line and column of the byte that ends at an offset.
func position(content []byte, offset int64) (line, column int) {
	if offset > int64(len(content)) {
		offset = int64(len(content))
	}
	before := string(content[:offset])
	line = strings.Count(before, "\n") + 1
	column = len(before) - strings.LastIndex(before, "\n") - 1
	if column < 1 {
		column = 1
	}
	return line, column
}

// judge runs the checks of event-log on an event before the command does its
// own, so that a file is judged whole before any call to git. The append runs
// them again under the lock.
func (c *Context) judge(command string, state *board.State, e board.Event) error {
	e.Actor = c.actor.name
	prepared, err := board.Prepare(state, e)
	if err == nil && state.LastSeq > 0 {
		prepared.Seq, prepared.At = state.LastSeq+1, state.LastAt
		err = board.Check(state, prepared)
	}
	var refused *board.Error
	if !errors.As(err, &refused) {
		return err
	}
	// Only the field: the seq is that of an event that was never written.
	message := fmt.Sprintf("%s: %s", refused.Field, refused.Msg)
	if strings.HasPrefix(refused.Field, "data") {
		return c.misfit(command, "%s", message)
	}
	return Refuse("factory %s: %s", command, message)
}
