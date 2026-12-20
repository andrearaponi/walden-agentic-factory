package cli

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
)

// Check published commands before invoking them. Do not feed arbitrary
// content of a rendered document (or its paths) to a shell.
func published(t *testing.T, doc string, phrases ...string) {
	t.Helper()
	for _, phrase := range phrases {
		if !strings.Contains(doc, phrase) {
			t.Fatalf("missing workflow instruction: %q", phrase)
		}
	}
	for _, old := range []string{"herdr agent ", "herdr integration", "HERDR_ENV", "herdr pane", "tab label", "tab name", "herdr tab", "hc send ", "hc run "} {
		if strings.Contains(strings.ToLower(doc), strings.ToLower(old)) {
			t.Fatalf("obsolete or unverified workflow instruction: %q", old)
		}
	}
}

func TestCorePublishedWorkflow(t *testing.T) {
	exe := buildServeBinary(t)
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"README.md", "SKILL.md"} {
		published(t, readFile(t, filepath.Join(root, name)), "hc --version", "hc --skill", "herdr-core",
			"OSC 7501", "operator's OK", "agents up --dry-run", "agents send orchestrator --text",
			"agents read", "hc attach --observe", "agents remove", "--update-product", "original")
	}
	runbook := readFile(t, filepath.Join(root, "references", "running.md"))
	published(t, runbook, "bin/factory agents list", "agents read <name>", "age alert", "unresolved reservation", "agents remove <name>")
	for _, mode := range []string{"product", "templates"} {
		t.Run(mode, func(t *testing.T) {
			rt := herdrtest.Install(t)
			home := filepath.Join(rt.Root, "home")
			t.Setenv("HOME", home)
			for _, skill := range []string{"herdr-core", "walden", "walden-testability"} {
				dir := filepath.Join(home, ".agents", "skills", skill)
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
				write(t, filepath.Join(dir, "SKILL.md"), "---\nname: "+skill+"\n---\n")
			}
			dir, product := filepath.Join(rt.Root, "a round"), filepath.Join(rt.Root, "product")
			init := &compiledCore{t, rt.Root, exe, rt}
			args := []string{"init", dir, "--skill", root, "--prefix", "wf"}
			if mode == "product" {
				init.run("", 0, "init", "--new-product", product, "--skill", root)
				published(t, readFile(t, filepath.Join(product, "factory", "team.tsv")), "{{PREFIX}}orchestrator\torchestrator\tpi\therdr-core\t")
				args = append(args, "--product", product)
			}
			published(t, init.run("", 0, args...), "hc --version", "hc --skill", "OSC 7501", "operator's OK", "agents up --dry-run", "agents send orchestrator")
			c := &compiledCore{t, dir, filepath.Join(dir, "bin", "factory"), rt}
			t.Cleanup(func() {
				if serve.ProbeServe(filepath.Join(dir, "state")) {
					if _, err := serve.Stop(context.Background(), dir, serve.StopOptions{}); err != nil {
						t.Error(err)
					}
				}
			})
			plan := readFile(t, filepath.Join(dir, "PLAN.md"))
			role := readFile(t, filepath.Join(dir, "roles", "orchestrator.md"))
			published(t, plan, "hc attach --observe", "OSC 7501", "operator's OK", "agents up --dry-run", "bin/factory agents read <name>", "agents remove <name>", "age alert")
			published(t, role, "herdr-core", "bin/factory wait", "bin/factory assign", "Never answer a dialog", "Do not send a second alert", "bin/factory resume")
			env := readFile(t, filepath.Join(dir, "factory.env"))
			published(t, env, `AGENT_PREFIX="wf-"`)
			if strings.Contains(env, "TAB_LABEL") || strings.Contains(role, "bin/factory notify") {
				t.Fatal("legacy setting or duplicate notification")
			}
			team := filepath.Join(dir, "team.tsv")
			rows := readFile(t, team)
			published(t, rows, "wf-orchestrator\torchestrator\tpi\therdr-core\t", "wf-spec\tspec\tpi\twalden, walden-testability\t",
				"wf-implementer\timplementer\tpi\twalden\t", "wf-reviewer\treviewer\tpi\twalden, walden-testability\t", "#off wf-usage\tmonitor\tclaude\tnone\t")
			write(t, team, strings.NewReplacer("<provider/model>", "stub/model", "<model>", "stub").Replace(rows))
			board := filepath.Join(dir, "board", "events.jsonl")
			preview := c.run("", 0, "agents", "up", "--dry-run")
			published(t, preview, "names: not checked", "wf-spec", "herdr-core", "walden-testability")
			if len(rt.Calls(t)) != 0 {
				t.Fatal("offline setup contacted Core")
			}
			published(t, c.run("", 0, "agents", "up"), "serve: started")
			published(t, c.run("", 0, "agents", "list"), "wf-orchestrator", "idle")
			c.run("", 0, "agents", "add", "usage")
			if _, err := os.Stat(board); !os.IsNotExist(err) {
				t.Fatalf("fresh round should have no board events: %v", err)
			}
			send := func(actor, name, flag, body string) {
				t.Helper()
				example := "bin/factory agents send " + name + " " + flag + " " + fmt.Sprintf("%q", body)
				published(t, strings.ReplaceAll(plan, "<name>", name), example)
				if strings.HasPrefix(body, "Hold:") || strings.HasPrefix(body, "Resume:") {
					published(t, runbook, example)
				}
				body = strings.ReplaceAll(body, "<full-name>", "wf-spec")
				address := c.reg().Members["wf-"+name].Address
				n := len(rt.Calls(t))
				c.run(actor, 0, "agents", "send", name, flag, body)
				sends := 0
				for _, q := range rt.Calls(t)[n:] {
					if q.Method == "terminal.send" {
						sends++
						if q.Address != address || !q.Literal || q.Digest != fmt.Sprintf("%x", sha256.Sum256([]byte(body))) {
							t.Fatalf("misdirected or altered input: %+v", q)
						}
					}
				}
				if sends != 1 {
					t.Fatalf("got %d submissions for %s", sends, example)
				}
			}
			send("", "orchestrator", "--text", "Read PLAN.md and start.")
			send("wf-orchestrator", "spec", "--control", "/new")
			send("wf-orchestrator", "spec", "--control", "/name <full-name>")
			send("wf-orchestrator", "usage", "--control", "/clear")
			send("", "usage", "--control", "/usage")
			if out := c.run("", 0, "agents", "read", "usage"); out != "fixture screen\n" {
				t.Fatal(out)
			}
			send("", "orchestrator", "--text", "Hold: finish the current step or pause it.")
			old := c.reg().Members["wf-orchestrator"]
			c.run("", 0, "agents", "remove", "orchestrator")
			c.run("", 0, "agents", "add", "orchestrator")
			if current := c.reg().Members["wf-orchestrator"]; old.ID == current.ID || old.Address == current.Address {
				t.Fatal("resume did not exercise a replacement")
			}
			send("", "orchestrator", "--text", "Resume: read PLAN.md and board/STATUS.md, then hand every open item back as your role says.")
			c.run("", 0, "serve", "--stop")
			if _, err := os.Stat(board); !os.IsNotExist(err) {
				t.Fatal("direct commands changed the board")
			}
			// An older round with active registrations must keep its own binary.
			legacy := filepath.Join(rt.Root, "legacy")
			init.run("", 0, "init", legacy, "--skill", root)
			bin := filepath.Join(legacy, "bin", "factory")
			write(t, bin, "original")
			write(t, filepath.Join(legacy, "state", "panes.tsv"), "spec\tp1\n")
			n := len(rt.Calls(t))
			published(t, init.run("", 1, "init", legacy, "--skill", root, "--update-scripts"), "original binary")
			published(t, init.run("", 1, "agents", "up", "--factory", legacy), "original binary")
			if readFile(t, bin) != "original" || len(rt.Calls(t)) != n {
				t.Fatal("touched legacy binary or contacted Core")
			}
		})
	}
}
