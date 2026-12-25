package cli

import (
	"context"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/status"
	"github.com/andrearaponi/walden-agentic-factory/internal/web"
)

func init() {
	register(Command{
		Path:    []string{"view"},
		Usage:   "view [--port <n>] [--every <seconds>] [--open] [--factory <folder>] [<factory-dir> ...]",
		Help:    "Serve a read-only local browser page for one or more factory folders.",
		Roles:   []string{anyone},
		Example: `factory view`,
		Order:   280,
		Flags: func(fs *flag.FlagSet) {
			fs.String("port", "4780", "loopback port on 127.0.0.1, 0..65535 (default 4780; 0 picks a free port)")
			fs.String("every", "20", "refresh interval in seconds, >= 1 (default 20; 1 clamps to 2)")
			fs.Bool("open", false, "open the view URL in the browser")
		},
		Args: [2]int{0, math.MaxInt},
		Run:  runView,
	})
}

func runView(c *Context) error {
	port, err := parseStrictIntRange(c.option("port"), 0, 65535)
	if err != nil {
		return Wrong("--port must be an integer from 0 to 65535, not %q", c.option("port"))
	}
	every, err := parseStrictIntRange(c.option("every"), 1, math.MaxInt)
	if err != nil {
		return Wrong("--every must be a positive integer, not %q", c.option("every"))
	}
	if every < 2 {
		every = 2
	}
	openFlag := c.option("open") == "true"

	folders, err := resolveViewFolders(c)
	if err != nil {
		return err
	}
	if len(folders) == 0 {
		return Wrong("no factory folder given: run from a factory's bin/ or pass <factory-dir> ...")
	}

	cfg := web.DefaultConfig()
	cfg.Folders = folders
	cfg.Every = every
	cfg.Now = c.Env.Now
	cfg.After = c.Env.After
	cfg.Zone = c.Env.Zone
	cfg.Home = os.Getenv("HOME")

	if rawKeep := os.Getenv("FACTORY_VIEW_KEEP"); rawKeep != "" {
		keepSec, parseErr := strconv.ParseFloat(rawKeep, 64)
		if parseErr != nil || math.IsNaN(keepSec) || math.IsInf(keepSec, 0) || keepSec < 0 {
			return Refuse("view: FACTORY_VIEW_KEEP must be a non-negative number of seconds, got %q", rawKeep)
		}
		cfg.Keep = time.Duration(keepSec * float64(time.Second))
	}
	if rawTimeout := os.Getenv("FACTORY_VIEW_SECONDS"); rawTimeout != "" {
		timeoutSec, parseErr := parseStrictIntRange(rawTimeout, 1, math.MaxInt)
		if parseErr != nil {
			return Refuse("view: FACTORY_VIEW_SECONDS must be a positive integer, got %q", rawTimeout)
		}
		cfg.ReadTimeout = time.Duration(timeoutSec) * time.Second
	}

	if c.Env.ViewReader != nil {
		cfg.Read = c.Env.ViewReader
	} else {
		checkSec, lowDiskGB, lockStaleMin, limErr := status.ParseEnvLimits(os.Getenv)
		if limErr != nil {
			return Refuse("view: %v", limErr)
		}
		cfg.Read = viewReader(c.Env, checkSec, lowDiskGB, lockStaleMin)
	}

	signals := c.Env.Signals
	if signals == nil {
		own := make(chan os.Signal, 1)
		signal.Notify(own, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
		defer signal.Stop(own)
		signals = own
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	doneWatch := make(chan struct{})
	go func() {
		select {
		case sig := <-signals:
			if sig != nil {
				cancel()
			}
		case <-doneWatch:
		}
	}()

	srv := web.New(cfg)
	onListen := func(url string) {
		fmt.Fprintf(c.Env.Stdout, "view: %s  (%d factory folder(s), read again every %d s; Ctrl-C stops it)\n",
			url, len(folders), every)
		if openFlag {
			if c.Env.OpenURL != nil {
				_ = c.Env.OpenURL(url)
			} else {
				_ = openBrowser(url)
			}
		}
	}

	serveErr := srv.ListenAndServe(ctx, port, onListen)
	close(doneWatch)
	if serveErr != nil {
		return Refuse("view: %v", serveErr)
	}
	return nil
}

// viewReader is how factory view reads a folder: the reading of status with the
// part Progress, which only the page shows.
func viewReader(env Env, checkSec, lowDiskGB, lockStaleMin int) web.Reader {
	return func(ctx context.Context, folder string) (*status.Data, error) {
		opts := status.DefaultOptions()
		opts.CheckSeconds = checkSec
		opts.LowDiskGB = lowDiskGB
		opts.LockStaleMin = lockStaleMin
		opts.Herdr = env.Herdr
		opts.Now = env.Now
		opts.After = env.After
		opts.Zone = env.Zone
		opts.WithTelemetry = false
		opts.Progress = true
		res, err := status.Read(ctx, folder, opts)
		if err != nil {
			return nil, err
		}
		return res.Data, nil
	}
}

func resolveViewFolders(c *Context) ([]string, error) {
	var raw []string
	if c.given("factory") {
		raw = append(raw, c.Factory)
	} else if c.Env.Exe != "" && filepath.Base(filepath.Dir(c.Env.Exe)) == "bin" {
		parent := filepath.Dir(filepath.Dir(c.Env.Exe))
		if info, err := os.Stat(filepath.Join(parent, "team.tsv")); err == nil && info.Mode().IsRegular() {
			raw = append(raw, parent)
		}
	}
	raw = append(raw, c.Args...)

	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, folder := range raw {
		abs, err := filepath.Abs(folder)
		if err != nil {
			return nil, Refuse("view: cannot resolve folder %q: %v", folder, err)
		}
		canon, err := filepath.EvalSymlinks(abs)
		if err != nil {
			canon = abs
		}
		if seen[canon] {
			continue
		}
		seen[canon] = true
		out = append(out, abs)
	}
	return out, nil
}

func parseStrictIntRange(raw string, minVal, maxVal int) (int, error) {
	if raw == "" {
		return 0, fmt.Errorf("empty")
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, fmt.Errorf("not an integer")
		}
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < minVal || n > maxVal {
		return 0, fmt.Errorf("out of range")
	}
	return n, nil
}

func openBrowser(url string) error {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	cmd := exec.Command(name, url)
	return cmd.Start()
}
