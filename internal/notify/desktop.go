package notify

import (
	"context"
	"io"
	"os/exec"
	"time"
)

// DesktopNotifier delivers a desktop notification via macOS osascript or Linux notify-send.
type DesktopNotifier interface {
	OSAScript(ctx context.Context, title, body string) error
	NotifySend(ctx context.Context, title, body string) error
}

// OSDesktop invokes osascript and notify-send directly with no shell.
type OSDesktop struct{}

// OSAScript delivers a macOS notification passing title and body as argv items
// after "--" so untrusted text and leading dashes are never parsed as options
// or interpolated into AppleScript.
func (OSDesktop) OSAScript(ctx context.Context, title, body string) error {
	cmd := exec.CommandContext(ctx, "osascript",
		"-e", "on run argv",
		"-e", "display notification (item 2 of argv) with title (item 1 of argv)",
		"-e", "end run",
		"--", title, body,
	)
	cmd.Stdin = nil
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	cmd.WaitDelay = time.Second
	return cmd.Run()
}

// NotifySend delivers a Linux notification via `notify-send -- <title> <body>`.
func (OSDesktop) NotifySend(ctx context.Context, title, body string) error {
	cmd := exec.CommandContext(ctx, "notify-send", "--", title, body)
	cmd.Stdin = nil
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	cmd.WaitDelay = time.Second
	return cmd.Run()
}
