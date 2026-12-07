package cli

// The options that several commands take, and how a command reads them.

import (
	"flag"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

// list is an option that may be repeated.
type list []string

func (l *list) String() string { return strings.Join(*l, " ") }

func (l *list) Set(value string) error {
	*l = append(*l, value)
	return nil
}

// options registers string options: each name with its help.
func options(fs *flag.FlagSet, nameHelp ...string) {
	for i := 0; i+1 < len(nameHelp); i += 2 {
		fs.String(nameHelp[i], "", nameHelp[i+1])
	}
}

func textOptions(fs *flag.FlagSet) {
	options(fs, "text", "the text", "file", "a file that holds the text, or - for standard input")
}

// option is the value of an option.
func (c *Context) option(name string) string { return c.Flags.Lookup(name).Value.String() }

// given says whether the call gave an option.
func (c *Context) given(name string) bool {
	found := false
	c.Flags.Visit(func(f *flag.Flag) { found = found || f.Name == name })
	return found
}

// repeated is the values of an option that may be repeated.
func (c *Context) repeated(name string) []string { return *c.Flags.Lookup(name).Value.(*list) }

// positive is the value of an option or an argument that is a number from 1.
func positive(what, value string) (int64, error) {
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n < 1 {
		return 0, Wrong("%s is a number from 1, not %q", what, value)
	}
	return n, nil
}

// arg is the argument at a position, or nothing.
func (c *Context) arg(i int) string {
	if i < len(c.Args) {
		return c.Args[i]
	}
	return ""
}

// read is the content of a file that a call names, or of standard input.
func (c *Context) read(path string) ([]byte, error) {
	if path == "-" {
		content, err := io.ReadAll(c.Env.Stdin)
		if err != nil {
			return nil, Wrong("cannot read standard input: %v", err)
		}
		return content, nil
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, Wrong("cannot read %s: %v", path, err)
	}
	return content, nil
}

// text is the text of a call, from --text or --file, byte for byte.
func (c *Context) text() (text string, given bool, err error) {
	switch {
	case c.given("text") && c.given("file"):
		return "", false, Wrong("give --text or --file, not both")
	case c.given("text"):
		text = c.option("text")
	case c.given("file"):
		content, err := c.read(c.option("file"))
		if err != nil {
			return "", false, err
		}
		text = string(content)
	default:
		return "", false, nil
	}
	// A text that goes into the data of an event would be changed without a
	// word.
	if !utf8.ValidString(text) {
		return "", false, Refuse("factory: the text is not valid UTF-8")
	}
	return text, true, nil
}

// required is the text of a command that needs one.
func (c *Context) required() (string, error) {
	text, given, err := c.text()
	if err == nil && !given {
		err = Wrong("give the text with --text or --file")
	}
	return text, err
}
