package setup

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func TestMain(m *testing.M) {
	code := m.Run()
	telemetrytest.RemoveProgram()
	os.Exit(code)
}

// launchSafetyEnv is the environment of the test without a launch ID and
// without a telemetry setting.
func launchSafetyEnv() []string {
	drop := map[string]bool{"FACTORY_LAUNCH_ID": true}
	for _, name := range otelSettingEnvKeys {
		drop[name] = true
	}
	var env []string
	for _, pair := range os.Environ() {
		if name, _, _ := strings.Cut(pair, "="); !drop[name] {
			env = append(env, pair)
		}
	}
	return env
}

func TestLaunchSafetyR3AC12(t *testing.T) {
	const (
		yes     = "- **Telemetry:** on, http://127.0.0.1:4318, full"
		envBoth = "ROUND=\"{{NAME}}\"\nOTEL_EXPORTER_OTLP_ENDPOINT=\"http://127.0.0.1:4318\"\nFACTORY_OTEL_CAPTURE=\"full\"\n"
	)
	program := telemetrytest.BuildProgram(t)
	root := repoRoot(t)
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	initRound := func(args ...string) (stderr string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second) // clock-bound
		defer cancel()
		cmd := exec.CommandContext(ctx, program.Path, append([]string{"init"}, args...)...)
		cmd.Env = launchSafetyEnv()
		var out, errOut bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errOut
		if err := cmd.Run(); err != nil {
			t.Fatalf("init %v: %v\n%s%s", args, err, out.String(), errOut.String())
		}
		return errOut.String()
	}

	templatePath := filepath.Join(root, "assets", "factory", "PLAN.md")
	templateBytes := read(templatePath)
	untouched := ""
	for _, line := range strings.Split(templateBytes, "\n") {
		if strings.HasPrefix(line, "- **Telemetry:** <") {
			untouched = line
		}
	}
	if untouched == "" || strings.Contains(untouched, "://") {
		t.Fatalf("the plan template has no untouched Telemetry line: %q", untouched)
	}

	// The plan of each case and, with @DIR@ for the folder of the round, the
	// bytes that 0.10.0 writes for it. They were recorded with 0.10.0 built
	// from the tag v0.10.0, by
	//   factory init --skill <tag> --new-product <product>
	//   factory init --skill <tag> --product <product> --name r2 --prefix p <round>
	// which write the plan with its placeholders filled and every other byte
	// as it is in the product.
	const head = "# {{NAME}}\n\nFactory folder: `{{FACTORY}}`, prefix `{{PREFIX}}`\n\n"
	const head010 = "# r2\n\nFactory folder: `@DIR@`, prefix `p-`\n\n"
	crlf := func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
	type planCase struct {
		name, plan, v010, want, prefix, round string
	}
	line := func(name, body, body010, want string) planCase {
		return planCase{name: name, plan: head + body, v010: head010 + body010, want: head010 + want, round: "r2", prefix: "p"}
	}
	same := func(name, body, want string) planCase { return line(name, body, body, want) }
	cases := []planCase{
		same("under Goal", "## Goal\n\n"+yes+"\n", "## Goal\n\n"+untouched+"\n"),
		same("under another heading", "## Team\n\n"+yes+"\n", "## Team\n\n"+untouched+"\n"),
		same("inside a comment", "## Goal\n<!--\n"+yes+"\n-->\n", "## Goal\n<!--\n"+untouched+"\n-->\n"),
		same("twice", "## Goal\n"+yes+"\n"+yes+"\n", "## Goal\n"+untouched+"\n"+untouched+"\n"),
		same("final period and spaces", "## Goal\n"+yes+".   \n", "## Goal\n"+untouched+"\n"),
		{name: "CRLF", plan: crlf(head + "## Goal\n" + yes + "\n"), v010: crlf(head010 + "## Goal\n" + yes + "\n"),
			want: crlf(head010 + "## Goal\n" + untouched + "\n"), round: "r2", prefix: "p"},
		{name: "a yes once filled", plan: head + "## Goal\n- **Telemetry:** on, http://127.0.0.1:4318, {{NAME}}\n",
			v010: strings.Replace(head010, "# r2", "# full", 1) + "## Goal\n" + yes + "\n",
			want: strings.Replace(head010, "# r2", "# full", 1) + "## Goal\n" + untouched + "\n", round: "full", prefix: "p"},
	}

	check := func(t *testing.T, dir, stderr, v010, want string) {
		t.Helper()
		got := read(filepath.Join(dir, "PLAN.md"))
		want = strings.ReplaceAll(want, "@DIR@", dir)
		if got != want {
			t.Errorf("PLAN.md:\n got %q\nwant %q", got, want)
		}
		// Every line that 0.10.0 wrote and that is not the yes is the same.
		old := strings.Split(strings.ReplaceAll(v010, "@DIR@", dir), "\n")
		now := strings.Split(got, "\n")
		if len(old) != len(now) {
			t.Fatalf("PLAN.md has %d lines, 0.10.0 wrote %d", len(now), len(old))
		}
		for i := range old {
			if old[i] != now[i] && !strings.HasPrefix(old[i], yes) {
				t.Errorf("line %d: %q, 0.10.0 wrote %q", i+1, now[i], old[i])
			}
		}
		if strings.Count(stderr, "\n") != 1 || !strings.Contains(stderr, "a yes for telemetry was left out") {
			t.Errorf("standard error = %q, want one line that says a yes was left out", stderr)
		}
		for _, private := range []string{"127.0.0.1", "4318", "full", "metadata", "http"} {
			if strings.Contains(strings.ReplaceAll(stderr, dir, ""), private) {
				t.Errorf("standard error repeats %q: %q", private, stderr)
			}
		}
	}
	newProduct := func(t *testing.T, plan string) string {
		t.Helper()
		product := makeProductFromSkill(t, root)
		write(filepath.Join(product, "factory", "PLAN.md"), plan)
		write(filepath.Join(product, "factory", "factory.env"), envBoth)
		return product
	}

	for i, tc := range cases {
		modes := []bool{false}
		if i == 0 || i == len(cases)-1 {
			modes = []bool{false, true}
		}
		for _, asItIs := range modes {
			name := tc.name
			if asItIs {
				name += ", as it is"
			}
			t.Run(name, func(t *testing.T) {
				product := newProduct(t, tc.plan)
				dir := filepath.Join(t.TempDir(), "round")
				args := []string{"--skill", root, "--product", product, "--name", tc.round, "--prefix", tc.prefix, dir}
				if asItIs {
					args = append([]string{"--as-it-is"}, args...)
				}
				check(t, dir, initRound(args...), tc.v010, tc.want)
				if read(filepath.Join(product, "factory", "PLAN.md")) != tc.plan || read(templatePath) != templateBytes {
					t.Error("init changed the product or the template")
				}
				if i == 0 && !asItIs {
					if err := os.Remove(filepath.Join(dir, "PLAN.md")); err != nil {
						t.Fatal(err)
					}
					check(t, dir, initRound(args...), tc.v010, tc.want)
				}
			})
		}
	}

	t.Run("in the plan template of another skill folder", func(t *testing.T) {
		skill := makeTestSkill(t)
		plan := head + "## Goal\n" + yes + "\n"
		write(filepath.Join(skill, "assets", "factory", "PLAN.md"), plan)
		dir := filepath.Join(t.TempDir(), "round")
		stderr := initRound("--skill", skill, "--name", "r2", "--prefix", "p", dir)
		check(t, dir, stderr, head010+"## Goal\n"+yes+"\n", head010+"## Goal\n- **Telemetry:** off\n")
		if read(filepath.Join(skill, "assets", "factory", "PLAN.md")) != plan {
			t.Error("init changed the template")
		}
	})

	t.Run("another answer is kept, and so is a yes of the operator", func(t *testing.T) {
		plan := head + "## Goal\n\n- **Telemetry:** off\n"
		product := newProduct(t, plan)
		dir := filepath.Join(t.TempDir(), "round")
		args := []string{"--skill", root, "--product", product, "--name", "r2", "--prefix", "p", dir}
		if stderr := initRound(args...); stderr != "" {
			t.Errorf("standard error = %q, want nothing", stderr)
		}
		want := strings.ReplaceAll(head010+"## Goal\n\n- **Telemetry:** off\n", "@DIR@", dir)
		if got := read(filepath.Join(dir, "PLAN.md")); got != want {
			t.Errorf("PLAN.md:\n got %q\nwant %q", got, want)
		}

		answered := strings.Replace(want, "- **Telemetry:** off", yes, 1)
		write(filepath.Join(dir, "PLAN.md"), answered)
		if stderr := initRound(args...); stderr != "" {
			t.Errorf("standard error on the same round = %q, want nothing", stderr)
		}
		if got := read(filepath.Join(dir, "PLAN.md")); got != answered {
			t.Errorf("init did not keep the operator's yes: %q", got)
		}
	})
}
