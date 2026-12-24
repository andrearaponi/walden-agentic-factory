// Command waiter stands in for a service, a daemon or a connector in the test
// of the teardown. It only waits, and ends by itself after a limit.
//
//	waiter serve --factory DIR [--ignore-interrupt]
//	waiter telemetry daemon --factory DIR
//	waiter start [--stay] <words> --factory DIR   starts "waiter <words> ..." in a session of its own
//	waiter connect [--stay]                       ends when its input ends
//
// A test passes a pipe as descriptor 3. The program writes "ready" there and
// keeps it open until it ends.
package main

import (
	"io"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"syscall"
	"time"
)

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		os.Exit(2)
	}
	end := time.After(90 * time.Second) // its own end

	if args[0] == "start" {
		stay := len(args) > 1 && args[1] == "--stay"
		child := args[1:]
		if stay {
			child = args[2:]
		}
		self, err := os.Executable()
		if err != nil {
			os.Exit(1)
		}
		cmd := exec.Command(self, child...)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		cmd.ExtraFiles = []*os.File{os.NewFile(3, "pipe")}
		if err := cmd.Start(); err != nil {
			os.Exit(1)
		}
		if stay {
			<-end
		}
		return
	}

	pipe := os.NewFile(3, "pipe")
	if slices.Contains(args, "--ignore-interrupt") {
		signal.Ignore(os.Interrupt)
	}
	ready := func() { _, _ = pipe.WriteString("ready\n") }
	if args[0] == "connect" && !slices.Contains(args, "--stay") {
		ready()
		done := make(chan struct{})
		go func() {
			_, _ = io.Copy(io.Discard, os.Stdin)
			close(done)
		}()
		select {
		case <-done:
		case <-end:
		}
		return
	}
	ready()
	<-end
}
