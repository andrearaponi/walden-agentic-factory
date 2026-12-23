package web

import (
	"bytes"
	"html"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/status"
)

var (
	healthDiv = regexp.MustCompile(`(?s)<div[^>]*>(.*?)</div>`)
	anyTag    = regexp.MustCompile(`<[^>]*>`)
)

// healthSection is the section Health of one panel, or empty.
func healthSection(panel string) string {
	_, rest, found := strings.Cut(panel, `<h3>Health</h3>`)
	if !found {
		return ""
	}
	section, _, _ := strings.Cut(rest, `</section>`)
	return section
}

// pageLines is the lines of a section without its tags.
func pageLines(section string) []string {
	var out []string
	for _, m := range healthDiv.FindAllStringSubmatch(section, -1) {
		out = append(out, html.UnescapeString(anyTag.ReplaceAllString(m[1], "")))
	}
	return out
}

// textLines is the lines of the section Health of the text, without their
// indentation.
func textLines(t *testing.T, data *status.Data) []string {
	t.Helper()
	var out bytes.Buffer
	if err := status.FormatText(&out, &status.Result{Data: data}); err != nil {
		t.Fatal(err)
	}
	var lines []string
	inside := false
	for _, l := range strings.Split(out.String(), "\n") {
		if strings.HasPrefix(l, "== ") {
			inside = l == "== Health"
		} else if inside {
			lines = append(lines, strings.TrimLeft(l, " "))
		}
	}
	return lines
}

func TestHealthPage(t *testing.T) {
	data := sampleData("demo")
	data.Health = status.HealthLines(status.HealthFacts{Queued: 1, Active: 2, Ready: 1,
		RoundOpen: []status.HealthStep{{Step: "verify", Holder: "demo-tester", State: "blocked",
			Age: status.HealthAge{Minutes: 55}}},
		RoundClosed: &status.HealthClosed{Step: "integration", Age: status.HealthAge{Minutes: 304}},
		Integration: &status.HealthIntegration{},
		Items: []status.HealthItem{
			{ID: "A", Result: &status.HealthResult{Repo: "<app>&co", Age: status.HealthAge{Minutes: 3}},
				Subject: "review on code"},
			{ID: "B", Step: &status.HealthStep{Step: "design", Holder: "demo-spec", State: "open",
				Age: status.HealthAge{Unknown: true}}},
		}})
	render := func(d *status.Data) string {
		return renderPanel(0, Entry{Folder: "/tmp/demo", Data: d}, "")
	}

	panel := render(data)
	items, health, agents := strings.Index(panel, `<h3>Items</h3>`), strings.Index(panel, `<h3>Health</h3>`),
		strings.Index(panel, `<h3>Agents</h3>`)
	if items < 0 || health < items || agents < health {
		t.Fatalf("Items at %d, Health at %d, Agents at %d: the section follows Items", items, health, agents)
	}
	want := []string{
		"items: 1 queued, 2 active (1 ready), 0 delivered, 0 integrated, 0 dropped",
		"waits: none",
		"round step verify 55 min, demo-tester, blocked",
		"round step closed last: integration, 5 h 4 min ago, without a review",
		"integration closed and never reviewed",
		"A: merged in <app>&co 3 min ago; fixes: 0 after round 0, 0 after code review",
		"code not reviewed",
		"review on code: no finding open",
		"B: no result yet; fixes: 0 after round 0, 0 after code review",
		"design time unknown, demo-spec, open; code not reviewed",
	}
	got := pageLines(healthSection(panel))
	if !slices.Equal(got, want) {
		t.Errorf("page:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if text := textLines(t, data); !slices.Equal(got, text) {
		t.Errorf("page and text differ:\n%s\ntext:\n%s", strings.Join(got, "\n"), strings.Join(text, "\n"))
	}
	if section := healthSection(panel); strings.Contains(section, "<app>") {
		t.Errorf("markup of a name is not escaped: %s", section)
	}

	if bare := render(sampleData("demo")); strings.Contains(bare, "Health") {
		t.Errorf("a reading without Health has a section: %s", bare)
	}
}
