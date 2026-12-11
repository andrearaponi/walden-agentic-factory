// Package notify delivers operator notifications through Herdr, desktop
// notifiers, or the terminal bell, records them in state/notifications.log,
// and emits the operator.notify OpenTelemetry spool record when enabled.
package notify

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/spool"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

// NotifierLimit bounds each external notification attempt (Herdr, osascript, notify-send).
const NotifierLimit = 10 * time.Second

// Options configures one operator notification call.
type Options struct {
	Factory string
	Title   string
	Body    string
	Stdout  io.Writer
	Stderr  io.Writer

	// Optional seams (nil defaults to OS/production implementations).
	Now     func() time.Time
	Zone    *time.Location
	After   func(time.Duration) <-chan time.Time
	Herdr   herdr.Client
	Desktop DesktopNotifier
}

// Send formats, logs, delivers, prints, and optionally spools one notification.
// It returns a non-nil error only when opts.Factory does not exist or is not a directory.
func Send(opts Options) error {
	if opts.Factory == "" {
		return fmt.Errorf("factory folder is empty")
	}
	info, err := os.Stat(opts.Factory)
	if err != nil {
		return fmt.Errorf("factory folder %s does not exist: %w", opts.Factory, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("factory folder %s is not a directory", opts.Factory)
	}
	absFactory, err := filepath.Abs(opts.Factory)
	if err != nil {
		return fmt.Errorf("cannot resolve factory folder %s: %w", opts.Factory, err)
	}
	realFactory, err := filepath.EvalSymlinks(absFactory)
	if err != nil {
		realFactory = absFactory
	}

	stdout := opts.Stdout
	if stdout == nil {
		stdout = io.Discard
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = io.Discard
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn()
	zone := opts.Zone
	if zone == nil {
		zone = view.MachineZone()
	}
	after := opts.After
	if after == nil {
		after = time.After
	}
	herdrClient := opts.Herdr
	if herdrClient == nil {
		herdrClient = herdr.CLI{}
	}
	desktop := opts.Desktop
	if desktop == nil {
		desktop = OSDesktop{}
	}

	roundName := (&round.Folder{Dir: absFactory, RealDir: realFactory}).Setting("ROUND")
	displayed := opts.Title
	if roundName != "" {
		displayed = "[" + roundName + "] " + opts.Title
	}

	appendNotificationLog(absFactory, now.In(zone), displayed, opts.Body, stderr)

	silent := os.Getenv("FACTORY_NOTIFY_SILENT") == "1"
	sent := false
	channel := "bell"

	if !silent {
		if os.Getenv("HERDR_ENV") == "1" {
			err := runWithTimeout(after, NotifierLimit, func(ctx context.Context) error {
				return herdrClient.NotifySound(ctx, displayed, opts.Body, "request")
			})
			if err == nil {
				sent = true
				channel = "herdr"
			}
		}
		if !sent {
			err := runWithTimeout(after, NotifierLimit, func(ctx context.Context) error {
				return desktop.OSAScript(ctx, displayed, opts.Body)
			})
			if err == nil {
				sent = true
				channel = "desktop"
			}
		}
		if !sent {
			err := runWithTimeout(after, NotifierLimit, func(ctx context.Context) error {
				return desktop.NotifySend(ctx, displayed, opts.Body)
			})
			if err == nil {
				sent = true
				channel = "desktop"
			}
		}
	}

	if !silent && !sent {
		_, _ = io.WriteString(stdout, "\a")
	}
	if opts.Body != "" {
		_, _ = fmt.Fprintf(stdout, "notify: %s — %s\n", displayed, opts.Body)
	} else {
		_, _ = fmt.Fprintf(stdout, "notify: %s\n", displayed)
	}

	var content map[string]string
	if opts.Body != "" {
		content = map[string]string{"notify.body": opts.Body}
	}
	spool.EmitLog(absFactory, spool.Log{
		EventName: "operator.notify",
		Time:      now,
		Body:      displayed,
		Severity:  "INFO",
		Attrs:     map[string]any{"notify.channel": channel},
		Content:   content,
	}, stderr)

	return nil
}

func appendNotificationLog(absFactory string, ts time.Time, displayed, body string, stderr io.Writer) {
	stateDir := filepath.Join(absFactory, "state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		fmt.Fprintf(stderr, "factory notify: cannot write state/notifications.log: %v\n", err)
		return
	}
	logPath := filepath.Join(stateDir, "notifications.log")
	f, err := os.OpenFile(logPath, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		fmt.Fprintf(stderr, "factory notify: cannot write state/notifications.log: %v\n", err)
		return
	}
	line := fmt.Sprintf("%s\t%s\t%s\n", ts.Format("2006-01-02 15:04"), displayed, body)
	_, writeErr := io.WriteString(f, line)
	closeErr := f.Close()
	if writeErr != nil {
		fmt.Fprintf(stderr, "factory notify: cannot write state/notifications.log: %v\n", writeErr)
		return
	}
	if closeErr != nil {
		fmt.Fprintf(stderr, "factory notify: cannot write state/notifications.log: %v\n", closeErr)
	}
}

func runWithTimeout(after func(time.Duration) <-chan time.Time, limit time.Duration, fn func(context.Context) error) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	timerCh := after(limit)
	done := make(chan error, 1)
	go func() {
		done <- fn(ctx)
	}()
	select {
	case err := <-done:
		return err
	case <-timerCh:
		cancel()
		err := <-done
		if err == nil {
			return context.DeadlineExceeded
		}
		return err
	}
}
