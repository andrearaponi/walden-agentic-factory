package agents

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

const (
	StartTimeout  = 180 * time.Second
	DaemonTimeout = 30 * time.Second
)

// Options configures a `factory agents` operation.
type Options struct {
	Factory string
	Stdout  io.Writer
	Stderr  io.Writer

	// Optional seams (nil defaults to production implementations).
	Now         func() time.Time
	After       func(time.Duration) <-chan time.Time
	Herdr       herdr.Client
	StartServe  func(ctx context.Context, factoryDir string) (stdout, why string)
	BeforeWrite func(path string) error // optional failure at an atomic publication boundary
}

func (o Options) stdout() io.Writer {
	if o.Stdout != nil {
		return o.Stdout
	}
	return io.Discard
}

func (o Options) stderr() io.Writer {
	if o.Stderr != nil {
		return o.Stderr
	}
	return io.Discard
}

func (o Options) now() func() time.Time {
	if o.Now != nil {
		return o.Now
	}
	return time.Now
}

func (o Options) after() func(time.Duration) <-chan time.Time {
	if o.After != nil {
		return o.After
	}
	return time.After
}

func fullName[V any](name string, known map[string]V, prefix string) string {
	if _, ok := known[name]; ok || prefix == "" || strings.HasPrefix(name, prefix) {
		return name
	}
	return prefix + name
}

func formatQuotedCommand(cmd []string) string {
	quoted := make([]string, len(cmd))
	for i, part := range cmd {
		quoted[i] = ShellQuote(part)
	}
	return "  " + strings.Join(quoted, " ")
}

// Up validates the complete selection before starting it in team order.
func Up(ctx context.Context, o Options, dryRun bool) error {
	if dryRun {
		return preview(ctx, o, "", "")
	}
	return startCore(ctx, o, "", "")
}

// Add enables a row or copies one only after a successful launch.
func Add(ctx context.Context, o Options, name, like string, dryRun bool) error {
	if name == "" {
		return errors.New("agents add needs a name")
	}
	if dryRun {
		return preview(ctx, o, name, like)
	}
	return startCore(ctx, o, name, like)
}
