package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/web"
)

// progressView is the page of factory view for the fixture: the reader that the
// command builds, given to the handler of the page, with a recorder and no port.
func (f *fixture) progressView() func(path string) string {
	f.t.Helper()
	env := f.env(nil, nil, nil)
	srv := web.New(web.Config{Folders: []string{f.dir}, Now: env.Now, Zone: env.Zone,
		Read: viewReader(env, 10, 0, 0)})
	handler := srv.Handler([]string{"view.test"})
	return func(path string) string {
		f.t.Helper()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://view.test"+path, nil))
		if rec.Code != http.StatusOK {
			f.t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
}

func TestProgressView(t *testing.T) {
	f := newFixture(t)
	f.zone = time.UTC
	f.clock = clocktest.New(fixtureNow)
	f.itemA()
	f.assigned("A", "wf-implementer", "implementation", "")
	get := f.progressView()

	page := get("/")
	for _, want := range []string{"<h3>Progress</h3>", "0 of 1 integrated", `<small class="now">open</small>`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %q", want)
		}
	}

	var entries []struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	body := get("/status.json")
	if err := json.Unmarshal([]byte(body), &entries); err != nil || len(entries) != 1 {
		t.Fatalf("status.json: %v %s", err, body)
	}
	var keys []string
	for k := range entries[0].Data {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	want := strings.Fields("agents at attention disk_free_gb events factory format herdr items paused_since resources round waiting")
	if !slices.Equal(keys, want) {
		t.Errorf("keys of format 1: %q", keys)
	}
	// The folder of the test carries its name.
	rest := strings.ReplaceAll(body, f.dir, "")
	if strings.Contains(strings.ToLower(rest), "progress") || strings.Contains(rest, "integrated,") {
		t.Errorf("status.json has a word of Progress: %s", body)
	}
}
