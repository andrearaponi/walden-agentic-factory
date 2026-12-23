package web

import (
	"context"
	"html"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/status"
)

func TestObserversPage(t *testing.T) {
	const (
		kept       = "wf-implementer-of-the-long-name1"
		unverified = "wf-reviewer-with-the-longer-name"
	)
	if len(kept) != 32 || len(unverified) != 32 {
		t.Fatalf("names of %d and %d characters", len(kept), len(unverified))
	}
	dir := makeScratchFactory(t, "page")
	if err := os.WriteFile(filepath.Join(dir, "team.tsv"), []byte(kept+"\timplementer\tpi\n"+unverified+"\treviewer\tpi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	team := herdrtest.RegisterTeam(t, dir, nil)
	change := func(name string, edit func(*herdr.Terminal)) {
		record := team.Records[name]
		record.Labels = maps.Clone(record.Labels)
		edit(&record)
		team.Core.Set(record)
	}
	change(kept, func(r *herdr.Terminal) { r.Keep = true })
	change(unverified, func(r *herdr.Terminal) { r.PID = 0 })

	// markup is a cause that nothing may read as markup.
	markup := ""
	read := func(ctx context.Context, folder string) (*status.Data, error) {
		opts := status.DefaultOptions()
		opts.Herdr, opts.WithTelemetry = team.Core, false
		res, err := status.Read(ctx, folder, opts)
		if err != nil {
			return nil, err
		}
		if markup != "" {
			res.Data.Agents[0].Cause = markup
		}
		return res.Data, nil
	}
	server := httptest.NewUnstartedServer(nil)
	address := server.Listener.Addr().String()
	if !strings.HasPrefix(address, "127.0.0.1:") {
		t.Fatalf("served on %s", address)
	}
	server.Config.Handler = New(Config{Folders: []string{dir}, Keep: 0, Read: read}).Handler([]string{address})
	server.Start()
	defer server.Close()
	page := func() string {
		t.Helper()
		response, err := server.Client().Get(server.URL)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != http.StatusOK {
			t.Fatalf("%d %v", response.StatusCode, err)
		}
		return string(body)
	}
	body := page()
	for name, said := range map[string]string{
		kept:       "?: keep is set on the terminal t1 of " + kept + ", so the round refuses it",
		unverified: "?: the terminal t2 of " + unverified + " could not be verified",
	} {
		row := `<b>` + name + `</b>`
		_, after, found := strings.Cut(body, row)
		entry, _, _ := strings.Cut(after, "</li>")
		if !found || !strings.Contains(html.UnescapeString(entry), said) {
			t.Fatalf("%s: %q", name, entry)
		}
	}
	// The step of a kept worker holds angle brackets, which stay text.
	if !strings.Contains(body, "&lt;address in that window&gt;") || strings.Contains(body, "<address in that window>") {
		t.Fatal("the next step is not shown as text")
	}

	markup = `<img src=x onerror=alert(1)> & <b>bold</b>`
	body = page()
	if strings.Contains(body, "<img") || !strings.Contains(body, "&lt;img src=x onerror=alert(1)&gt; &amp; &lt;b&gt;bold&lt;/b&gt;") {
		t.Fatal("a cause is read as markup")
	}
}
