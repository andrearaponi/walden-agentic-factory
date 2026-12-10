package web

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/status"
)

func strPtr(s string) *string { return &s }

func sampleData(round string) *status.Data {
	return &status.Data{
		Format:     1,
		Factory:    "/tmp/" + round,
		Round:      round,
		At:         "2026-12-09 12:00",
		Herdr:      true,
		Agents:     []status.Agent{},
		Items:      []status.Item{},
		Waiting:    status.Waiting{Blocking: []status.Question{}, NonBlocking: []status.Question{}},
		Resources:  []status.Resource{},
		DiskFreeGB: 50.2,
		Events:     []status.Event{},
		Attention:  []string{},
	}
}

func makeScratchFactory(t *testing.T, roundName string) string {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"board", "state"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "team.tsv"), []byte("t-orch\torchestrator\tpi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	locks := filepath.Join(t.TempDir(), "locks")
	if err := os.MkdirAll(locks, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte("ROUND=\""+roundName+"\"\nLOCK_DIR=\""+locks+"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func checksumTree(t *testing.T, root string) map[string][32]byte {
	t.Helper()
	out := make(map[string][32]byte)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		out[rel] = sha256.Sum256(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestWeb_R8_AC7_CacheReuse(t *testing.T) {
	clk := clocktest.New(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	var calls atomic.Int32
	cfg := DefaultConfig()
	cfg.Folders = []string{"/f1"}
	cfg.Keep = 5 * time.Second // clock-bound
	cfg.Now = clk.Now
	cfg.After = clk.After
	cfg.Zone = time.UTC
	cfg.Read = func(ctx context.Context, folder string) (*status.Data, error) {
		calls.Add(1)
		return sampleData("r1"), nil
	}

	srv := New(cfg)
	h := srv.Handler([]string{"127.0.0.1:4780", "localhost:4780"})

	req1 := httptest.NewRequest(http.MethodGet, "/", nil)
	req1.Host = "127.0.0.1:4780"
	h.ServeHTTP(httptest.NewRecorder(), req1)

	clk.Advance(2 * time.Second) // clock-bound
	req2 := httptest.NewRequest(http.MethodGet, "/status.json", nil)
	req2.Host = "127.0.0.1:4780"
	h.ServeHTTP(httptest.NewRecorder(), req2)

	if got := calls.Load(); got != 1 {
		t.Fatalf("reader calls = %d, want 1 within cache TTL", got)
	}

	t.Run("cancelled request does not poison cache for healthy clients", func(t *testing.T) {
		clk2 := clocktest.New(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
		var calls2 atomic.Int32
		started := make(chan struct{})
		cfg2 := DefaultConfig()
		cfg2.Folders = []string{"/f1", "/f2"}
		cfg2.Keep = 5 * time.Second // clock-bound
		cfg2.Now = clk2.Now
		cfg2.After = clk2.After
		cfg2.Zone = time.UTC
		cfg2.Read = func(ctx context.Context, folder string) (*status.Data, error) {
			n := calls2.Add(1)
			if n == 1 {
				close(started)
				<-ctx.Done()
				return nil, ctx.Err()
			}
			return sampleData("healthy-" + filepath.Base(folder)), nil
		}
		h2 := New(cfg2).Handler([]string{"127.0.0.1:4780"})

		reqCtx, cancel := context.WithCancel(context.Background())
		req1 := httptest.NewRequest(http.MethodGet, "/status.json", nil).WithContext(reqCtx)
		req1.Host = "127.0.0.1:4780"
		done1 := make(chan struct{})
		go func() {
			defer close(done1)
			h2.ServeHTTP(httptest.NewRecorder(), req1)
		}()
		<-started
		cancel()
		select {
		case <-done1:
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("cancelled request did not finish")
		}
		// Remaining folder /f2 must not have been read after cancellation.
		if got := calls2.Load(); got != 1 {
			t.Fatalf("calls after cancelled first folder = %d, want 1", got)
		}

		// 1 s later (within 5 s Keep window), a healthy client must get fresh healthy data.
		clk2.Advance(1 * time.Second) // clock-bound
		rec2 := httptest.NewRecorder()
		req2 := httptest.NewRequest(http.MethodGet, "/status.json", nil)
		req2.Host = "127.0.0.1:4780"
		h2.ServeHTTP(rec2, req2)
		if rec2.Code != http.StatusOK {
			t.Fatalf("healthy client status = %d, want 200", rec2.Code)
		}
		var entries []Entry
		if err := json.Unmarshal(rec2.Body.Bytes(), &entries); err != nil {
			t.Fatal(err)
		}
		if len(entries) != 2 || entries[0].Data == nil || entries[0].Data.Round != "healthy-f1" ||
			entries[1].Data == nil || entries[1].Data.Round != "healthy-f2" {
			t.Fatalf("cache was poisoned by cancelled request: %+v", entries)
		}
		if got := calls2.Load(); got != 3 {
			t.Fatalf("calls = %d, want 3 (1 cancelled + 2 healthy)", got)
		}
	})
}

func TestWeb_R8_AC8_BrokenAndTimeoutFolder(t *testing.T) {
	validDir := makeScratchFactory(t, "good-round")
	plainDir := t.TempDir()
	failDir := "/virtual/fail"
	badFmtDir := "/virtual/badformat"
	hangDir := "/virtual/hang"

	clk := clocktest.New(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	cfg := DefaultConfig()
	cfg.Folders = []string{validDir, plainDir, failDir, badFmtDir, hangDir}
	cfg.ReadTimeout = 10 * time.Second // clock-bound
	cfg.Now = clk.Now
	cfg.After = clk.After
	cfg.Zone = time.UTC
	hangEntered := make(chan struct{})
	cfg.Read = func(ctx context.Context, folder string) (*status.Data, error) {
		switch folder {
		case failDir:
			return nil, errors.New("disk read boom")
		case badFmtDir:
			return &status.Data{Format: 2, Factory: folder, Round: "future"}, nil
		case hangDir:
			close(hangEntered)
			<-ctx.Done()
			return nil, ctx.Err()
		default:
			opts := status.DefaultOptions()
			opts.Now = clk.Now
			opts.After = clk.After
			opts.Zone = time.UTC
			opts.DiskFree = func(string) (float64, error) { return 40.0, nil }
			res, err := status.Read(ctx, folder, opts)
			if err != nil {
				return nil, err
			}
			return res.Data, nil
		}
	}

	srv := New(cfg)
	h := srv.Handler([]string{"127.0.0.1:4780", "localhost:4780"})

	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		req := httptest.NewRequest(http.MethodGet, "/status.json", nil)
		req.Host = "127.0.0.1:4780"
		h.ServeHTTP(rec, req)
	}()
	// Wait until hangDir is running and all 5 folders have registered their timeout timers.
	<-hangEntered
	clk.BlockUntil(5)
	clk.Advance(11 * time.Second) // clock-bound
	select {
	case <-done:
	case <-time.After(5 * time.Second): // clock-bound
		t.Fatal("handler did not finish after ReadTimeout")
	}

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var entries []Entry
	if err := json.Unmarshal(rec.Body.Bytes(), &entries); err != nil {
		t.Fatalf("bad JSON: %v", err)
	}
	if len(entries) != 5 {
		t.Fatalf("len(entries) = %d, want 5", len(entries))
	}
	if entries[0].Data == nil || entries[0].Data.Round != "good-round" || entries[0].Error != "" {
		t.Fatalf("entry 0 = %+v", entries[0])
	}
	for i := 1; i < 5; i++ {
		if entries[i].Data != nil || entries[i].Error == "" {
			t.Fatalf("entry %d should have error and nil data: %+v", i, entries[i])
		}
	}
	if !strings.Contains(entries[3].Error, "form that this page does not know") {
		t.Errorf("bad format error = %q", entries[3].Error)
	}
	if !strings.Contains(entries[4].Error, "took more than 10 seconds") {
		t.Errorf("timeout error = %q", entries[4].Error)
	}

	// GET / renders valid panel and "not read" panels for failed folders (cached).
	recHTML := httptest.NewRecorder()
	reqHTML := httptest.NewRequest(http.MethodGet, "/", nil)
	reqHTML.Host = "127.0.0.1:4780"
	h.ServeHTTP(recHTML, reqHTML)
	if recHTML.Code != http.StatusOK {
		t.Fatalf("HTML status = %d", recHTML.Code)
	}
	body := recHTML.Body.String()
	if !strings.Contains(body, "good-round") || strings.Count(body, `<p class="lampword">not read</p>`) != 4 {
		t.Errorf("HTML missing expected panels:\n%s", body)
	}
}

func TestWeb_R8_AC10_CacheExpiryAndDisabled(t *testing.T) {
	clk := clocktest.New(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	var calls atomic.Int32
	cfg := DefaultConfig()
	cfg.Folders = []string{"/f1"}
	cfg.Now = clk.Now
	cfg.After = clk.After
	cfg.Zone = time.UTC
	cfg.Read = func(ctx context.Context, folder string) (*status.Data, error) {
		calls.Add(1)
		return sampleData("r1"), nil
	}

	srv := New(cfg)
	h := srv.Handler([]string{"127.0.0.1:4780"})
	hit := func() {
		req := httptest.NewRequest(http.MethodGet, "/status.json", nil)
		req.Host = "127.0.0.1:4780"
		h.ServeHTTP(httptest.NewRecorder(), req)
	}

	hit()
	clk.Advance(6 * time.Second) // clock-bound
	hit()
	if got := calls.Load(); got != 2 {
		t.Fatalf("calls after 6s expiry = %d, want 2", got)
	}

	// Keep == 0 disables caching: every request re-reads.
	calls.Store(0)
	cfg.Keep = 0
	srv0 := New(cfg)
	h0 := srv0.Handler([]string{"127.0.0.1:4780"})
	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/status.json", nil)
		req.Host = "127.0.0.1:4780"
		h0.ServeHTTP(httptest.NewRecorder(), req)
	}
	if got := calls.Load(); got != 3 {
		t.Fatalf("calls with Keep=0 = %d, want 3", got)
	}
}

func TestWeb_R9_AC1_HostHeaderGuard(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Folders = []string{"/f1"}
	cfg.Read = func(ctx context.Context, folder string) (*status.Data, error) {
		return sampleData("secret-round"), nil
	}
	h := New(cfg).Handler([]string{"127.0.0.1:4780", "localhost:4780"})

	for _, host := range []string{"factory.example:4780", "127.0.0.1:1", ""} {
		for _, path := range []string{"/", "/status.json"} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Host = host
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Errorf("Host %q %s: status = %d, want 403", host, path, rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
				t.Errorf("Host %q %s: Content-Type = %q", host, path, ct)
			}
			if strings.Contains(rec.Body.String(), "secret-round") {
				t.Errorf("Host %q %s leaked factory data", host, path)
			}
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "localhost:4780"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("localhost:4780 status = %d, want 200", rec.Code)
	}
}

func TestWeb_R9_AC2_MethodGuard(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Folders = []string{"/f1"}
	cfg.Read = func(ctx context.Context, folder string) (*status.Data, error) {
		return sampleData("r1"), nil
	}
	h := New(cfg).Handler([]string{"127.0.0.1:4780"})

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions} {
		for _, path := range []string{"/", "/status.json"} {
			req := httptest.NewRequest(method, path, nil)
			req.Host = "127.0.0.1:4780"
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s: status = %d, want 405", method, path, rec.Code)
			}
		}
	}
}

func TestWeb_R9_AC3_HeadZeroBodyBytes(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Folders = []string{"/f1"}
	cfg.Read = func(ctx context.Context, folder string) (*status.Data, error) {
		return sampleData("r1"), nil
	}
	srv := New(cfg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	urlCh := make(chan string, 1)
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe(ctx, 0, func(u string) { urlCh <- u })
	}()

	var baseURL string
	select {
	case baseURL = <-urlCh:
	case <-time.After(5 * time.Second): // clock-bound
		t.Fatal("server did not listen")
	}
	addr := strings.TrimSuffix(strings.TrimPrefix(baseURL, "http://"), "/")

	for _, path := range []string{"/", "/status.json"} {
		resp, err := http.Get(baseURL + strings.TrimPrefix(path, "/"))
		if err != nil {
			t.Fatal(err)
		}
		getBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		conn, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		rawReq := fmt.Sprintf("HEAD %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", path, addr)
		if _, err := conn.Write([]byte(rawReq)); err != nil {
			conn.Close()
			t.Fatal(err)
		}
		rawResp, err := io.ReadAll(conn)
		conn.Close()
		if err != nil {
			t.Fatal(err)
		}

		headPart, bodyPart, found := strings.Cut(string(rawResp), "\r\n\r\n")
		if !found {
			t.Fatalf("HEAD %s: missing header terminator", path)
		}
		if !strings.HasPrefix(headPart, "HTTP/1.1 200 OK") {
			t.Errorf("HEAD %s: status line:\n%s", path, headPart)
		}
		wantCL := fmt.Sprintf("Content-Length: %d", len(getBody))
		if !strings.Contains(headPart, wantCL) {
			t.Errorf("HEAD %s: missing %q in:\n%s", path, wantCL, headPart)
		}
		if len(bodyPart) != 0 {
			t.Errorf("HEAD %s: got %d body bytes, want 0", path, len(bodyPart))
		}
	}

	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("ListenAndServe: %v", err)
	}
}

func TestWeb_R9_AC4_ClosedRoutes(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Folders = []string{"/f1"}
	cfg.Read = func(ctx context.Context, folder string) (*status.Data, error) {
		return sampleData("r1"), nil
	}
	srv := New(cfg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	urlCh := make(chan string, 1)
	go func() { _ = srv.ListenAndServe(ctx, 0, func(u string) { urlCh <- u }) }()
	baseURL := <-urlCh
	addr := strings.TrimSuffix(strings.TrimPrefix(baseURL, "http://"), "/")

	rawStatus := func(target string) int {
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		_, _ = fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", target, addr)
		resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}

	if code := rawStatus("/board/STATUS.md"); code != http.StatusNotFound {
		t.Errorf("GET /board/STATUS.md = %d, want 404", code)
	}
	if code := rawStatus("/../factory.env"); code != http.StatusNotFound {
		t.Errorf("GET /../factory.env = %d, want 404", code)
	}
	if code := rawStatus("/?anything=1"); code != http.StatusOK {
		t.Errorf("GET /?anything=1 = %d, want 200", code)
	}
}

func TestWeb_R9_AC5_SecurityHeadersAndCSP(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Folders = []string{"/f1"}
	cfg.Read = func(ctx context.Context, folder string) (*status.Data, error) {
		return sampleData("r1"), nil
	}
	h := New(cfg).Handler([]string{"127.0.0.1:4780"})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "127.0.0.1:4780"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	hdr := rec.Header()
	if hdr.Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", hdr.Get("Cache-Control"))
	}
	if hdr.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q", hdr.Get("X-Content-Type-Options"))
	}
	if hdr.Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("Referrer-Policy = %q", hdr.Get("Referrer-Policy"))
	}
	serverHdr := strings.ToLower(hdr.Get("Server"))
	if strings.Contains(serverHdr, "go") || strings.Contains(serverHdr, "python") {
		t.Errorf("Server header exposes runtime: %q", hdr.Get("Server"))
	}

	csp := hdr.Get("Content-Security-Policy")
	for _, want := range []string{
		"default-src 'none'",
		"connect-src 'self'",
		"img-src data:",
		"base-uri 'none'",
		"form-action 'none'",
		"frame-ancestors 'none'",
	} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP missing %q: %s", want, csp)
		}
	}

	body := rec.Body.String()
	styleRe := regexp.MustCompile(`(?s)<style>(.*?)</style>`)
	scriptRe := regexp.MustCompile(`(?s)<script>(.*?)</script>`)
	styleM := styleRe.FindStringSubmatch(body)
	scriptM := scriptRe.FindStringSubmatch(body)
	if len(styleM) != 2 || len(scriptM) != 2 {
		t.Fatal("failed to extract <style> or <script>")
	}
	hashOf := func(s string) string {
		sum := sha256.Sum256([]byte(s))
		return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	if !strings.Contains(csp, "style-src "+hashOf(styleM[1])) {
		t.Errorf("CSP style-src hash mismatch:\nCSP: %s\nwant: %s", csp, hashOf(styleM[1]))
	}
	if !strings.Contains(csp, "script-src "+hashOf(scriptM[1])) {
		t.Errorf("CSP script-src hash mismatch:\nCSP: %s\nwant: %s", csp, hashOf(scriptM[1]))
	}
}

func TestWeb_R9_AC6_HTMLEscaping(t *testing.T) {
	d := sampleData(`<script>alert(1)</script> & "round"`)
	d.Waiting.Blocking = []status.Question{{
		Number: strPtr("1"), Asked: strPtr("2026-12-09 11:50"), Item: strPtr("<b>A</b>"),
		Text: `for operator: <script>alert(1)</script> <b>bold</b> <i>italic</i> "quotes" &`,
	}}
	d.Items = []status.Item{{
		Item: "A", Feature: "<i>feat</i>", Phase: `spec <b>detail</b>`, Step: "spec", Open: true,
	}}
	d.Events = []status.Event{{At: strPtr("2026-12-09 11:55"), Text: `<script>alert(1)</script> & ev`}}
	d.Attention = []string{`<script>alert(1)</script> attention`}

	htmlPage := Page([]Entry{
		{Folder: "/f1", Data: d},
		{Folder: "/f2", Error: `<script>alert(1)</script> err`},
	}, "12:00:00", 20, "")

	if strings.Contains(htmlPage, "<script>alert(1)") {
		t.Fatal("unescaped <script>alert(1) present in HTML")
	}
	if count := strings.Count(htmlPage, "<script"); count != 1 {
		t.Fatalf("found %d <script tags, want exactly 1", count)
	}
	for _, escaped := range []string{"&lt;script&gt;alert(1)&lt;/script&gt;", "&lt;b&gt;bold&lt;/b&gt;", "&lt;i&gt;italic&lt;/i&gt;", "&#34;quotes&#34;", "&amp;"} {
		if !strings.Contains(htmlPage, escaped) {
			t.Errorf("missing escaped string %q", escaped)
		}
	}
}

func TestWeb_R9_AC7_ReadOnlyServing(t *testing.T) {
	dir := makeScratchFactory(t, "readonly-round")
	before := checksumTree(t, dir)

	cfg := DefaultConfig()
	cfg.Folders = []string{dir}
	cfg.Zone = time.UTC
	h := New(cfg).Handler([]string{"127.0.0.1:4780"})

	requests := []struct{ method, path, host string }{
		{http.MethodGet, "/", "127.0.0.1:4780"},
		{http.MethodGet, "/status.json", "127.0.0.1:4780"},
		{http.MethodHead, "/", "127.0.0.1:4780"},
		{http.MethodPost, "/", "127.0.0.1:4780"},
		{http.MethodGet, "/", "evil.example:4780"},
		{http.MethodGet, "/board/STATUS.md", "127.0.0.1:4780"},
	}
	for _, tc := range requests {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Host = tc.host
		h.ServeHTTP(httptest.NewRecorder(), req)
	}

	after := checksumTree(t, dir)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("factory folder mutated during HTTP requests:\nbefore=%v\nafter=%v", before, after)
	}
}

func TestWeb_R10_AC1_StatusJSONArray(t *testing.T) {
	f1 := makeScratchFactory(t, "round-one")
	f2 := makeScratchFactory(t, "round-two")
	plain := t.TempDir()

	cfg := DefaultConfig()
	cfg.Folders = []string{f1, f2, plain}
	cfg.Zone = time.UTC
	h := New(cfg).Handler([]string{"127.0.0.1:4780"})

	req := httptest.NewRequest(http.MethodGet, "/status.json", nil)
	req.Host = "127.0.0.1:4780"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("status=%d ct=%q", rec.Code, rec.Header().Get("Content-Type"))
	}
	var raw []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) != 3 {
		t.Fatalf("len = %d, want 3", len(raw))
	}
	for i := 0; i < 2; i++ {
		keys := mapKeys(raw[i])
		if !reflect.DeepEqual(keys, []string{"data", "folder"}) {
			t.Errorf("entry %d keys = %v, want [data folder]", i, keys)
		}
		dataObj := raw[i]["data"].(map[string]any)
		if dataObj["format"] != float64(1) {
			t.Errorf("entry %d format = %v, want 1", i, dataObj["format"])
		}
	}
	if keys := mapKeys(raw[2]); !reflect.DeepEqual(keys, []string{"error", "folder"}) {
		t.Errorf("entry 2 keys = %v, want [error folder]", keys)
	}
}

func TestWeb_R10_AC2_PageShellAndTitle(t *testing.T) {
	d1 := sampleData("alpha")
	d1.Waiting.Blocking = []status.Question{
		{Number: strPtr("1"), Text: "Q1"},
		{Number: strPtr("2"), Text: "Q2"},
	}
	d2 := sampleData("beta")

	p1 := Page([]Entry{{Folder: "/a", Data: d1}, {Folder: "/b", Data: d2}}, "12:00:00", 7, "")
	for _, want := range []string{
		`<html lang="en" data-every="7">`,
		`<noscript><meta http-equiv="refresh" content="7"></noscript>`,
		`id="stale"`,
		`<title>(2) alpha · beta — factory view</title>`,
	} {
		if !strings.Contains(p1, want) {
			t.Errorf("blocking title page missing %q", want)
		}
	}

	d1.Waiting.Blocking = nil
	d1.Attention = []string{"something"}
	p2 := Page([]Entry{{Folder: "/a", Data: d1}, {Folder: "/b", Error: "broken"}}, "12:00:00", 20, "")
	if !strings.Contains(p2, `<title>(!) alpha · b — factory view</title>`) {
		t.Errorf("attention/broken title mismatch:\n%s", p2)
	}

	d1.Attention = nil
	p3 := Page([]Entry{{Folder: "/a", Data: d1}, {Folder: "/b", Data: d2}}, "12:00:00", 20, "")
	if !strings.Contains(p3, `<title>alpha · beta — factory view</title>`) {
		t.Errorf("clean title mismatch:\n%s", p3)
	}
}

func TestWeb_R10_AC3_PanelStatesAndSections(t *testing.T) {
	home := "/home/tester"

	// 1. broken
	eBroken := Entry{Folder: home + "/f-broken", Error: "no team.tsv"}
	// 2. waiting
	dWait := sampleData("r-wait")
	dWait.Waiting.Blocking = []status.Question{{Number: strPtr("1"), Asked: strPtr("2026-12-09 11:45"), Item: strPtr("A"), Text: "for operator: ok?"}}
	dWait.Waiting.NonBlocking = []status.Question{{Number: strPtr("2"), Asked: strPtr("2026-12-09 11:50"), Text: "for operator: default?"}}
	// 3. attention
	dAtt := sampleData("r-att")
	dAtt.Attention = []string{"disk low"}
	// 4. paused + !herdr
	dPaused := sampleData("r-paused")
	dPaused.PausedSince = strPtr("2026-12-09 11:00")
	dPaused.Herdr = false
	dPaused.Agents = []status.Agent{{Name: "a1", Role: "orchestrator", Status: "?"}}
	// 5. working with agents, resources, events
	dWork := sampleData("r-work")
	dWork.Agents = []status.Agent{
		{Name: "a-work", Role: "implementer", Status: "working"},
		{Name: "a-blk", Role: "spec", Status: "blocked"},
		{Name: "a-free", Role: "reviewer", Status: "idle"},
		{Name: "a-off", Role: "tester", Status: "not running", TakenByPane: "w9:p9"},
	}
	dWork.Resources = []status.Resource{
		{Name: "db", State: "held", By: "this factory", Owner: "123 2026-12-09T11:00:00Z"},
		{Name: "stack", State: "dirty", Mark: strPtr("dead holder")},
	}
	dWork.Events = []status.Event{{At: strPtr("2026-12-09 11:58"), Text: "orch: A added"}}
	// 6. quiet
	dQuiet := sampleData("r-quiet")

	htmlPage := Page([]Entry{
		eBroken,
		{Folder: home + "/f-wait", Data: dWait},
		{Folder: home + "/f-att", Data: dAtt},
		{Folder: home + "/f-paused", Data: dPaused},
		{Folder: home + "/f-work", Data: dWork},
		{Folder: home + "/f-quiet", Data: dQuiet},
	}, "12:00:00", 20, home)

	for _, want := range []string{
		`is-broken`, `not read`,
		`is-waiting`, `waiting on you`,
		`is-attention`, `attention`,
		`is-paused`, `paused`, `Paused since 2026-12-09 11:00.`,
		`Herdr could not be asked what the agents are doing: start factory view in a pane inside Herdr.`,
		`<b>?<small>/1</small></b>agents working`,
		`is-working`, `working`,
		`is-quiet`, `quiet`,
		`~/f-wait`,
		`<li class="working">`, `<li class="blocked">`, `<li class="free">`, `<li class="off">`,
		`in pane w9:p9`,
		`<li class="dirty">`, `left dirty`, `dead holder`,
		`held by this factory`,
		`<time>12-09 11:58</time>`,
		`<details id="f1-others">`,
	} {
		if !strings.Contains(htmlPage, want) {
			t.Errorf("Page missing %q", want)
		}
	}
}

func TestWeb_R10_AC4_AgeFormatter(t *testing.T) {
	cases := []struct {
		asked, at, want string
	}{
		{"2026-12-09 10:00", "2026-12-09 10:00", "0 min"},
		{"2026-12-09 10:00", "2026-12-09 10:59", "59 min"},
		{"2026-12-09 10:00", "2026-12-09 11:00", "1 h 0 min"},
		{"2026-12-09 10:00", "2026-12-10 09:59", "23 h 59 min"},
		{"2026-12-09 10:00", "2026-12-10 10:00", "1 d 0 h"},
		{"2026-11-30 22:00", "2026-12-03 02:15", "2 d 4 h"},
		{"2026-12-09 12:05", "2026-12-09 12:00", ""},
		{"", "2026-12-09 12:00", ""},
		{"not-a-time", "2026-12-09 12:00", ""},
		{"2026-12-09 10:00", "", ""},
	}
	for _, tc := range cases {
		if got := Age(tc.asked, tc.at); got != tc.want {
			t.Errorf("Age(%q, %q) = %q, want %q", tc.asked, tc.at, got, tc.want)
		}
	}
}

func TestWeb_R10_AC5_ItemSortingAndDetails(t *testing.T) {
	d := sampleData("sort-round")
	d.Items = []status.Item{
		{Item: "Q1", Feature: "q1", Phase: "queued", Step: "queued", Open: true},
		{Item: "DEL", Feature: "del", Phase: "delivered", Step: "delivered", Open: false, Over: true},
		{Item: "UNK", Feature: "unk", Phase: "custom state", Step: "", Open: true},
		{Item: "IMP1", Feature: "imp1", Phase: "implementation (implementation)", Step: "implementation", Open: true},
		{Item: "DRP", Feature: "drp", Phase: "dropped", Step: "dropped", Open: false, Over: true},
		{Item: "INT", Feature: "int", Phase: "integrated — merged", Step: "integrated", Open: false, Over: false},
		{Item: "IMP2", Feature: "imp2", Phase: "implementation: paused", Step: "implementation", Open: true},
		{Item: "RDY", Feature: "rdy", Phase: "ready", Step: "ready", Open: false, Over: false},
		{Item: "REV", Feature: "rev", Phase: "review (review on code)", Step: "review", Open: true},
		{Item: "R0", Feature: "r0", Phase: "round 0 (round0 on design)", Step: "round 0", Open: true},
		{Item: "SPC", Feature: "spc", Phase: "spec (design)", Step: "spec", Open: true},
		{Item: "REP", Feature: "rep", Phase: "reproduction", Step: "reproduction", Open: true},
		{Item: "PRP", Feature: "prp", Phase: "preparation", Step: "preparation", Open: true},
		{Item: "DON", Feature: "don", Phase: "done", Step: "done", Open: false, Over: true},
		{Item: "MRG", Feature: "mrg", Phase: "merged", Step: "merged", Open: false, Over: true},
	}

	htmlPage := Page([]Entry{{Folder: "/f", Data: d}}, "12:00:00", 20, "")
	trRe := regexp.MustCompile(`<tr class="(open|held|over)"><td><b>([^<]+)</b>`)
	matches := trRe.FindAllStringSubmatch(htmlPage, -1)
	gotIDs := make([]string, len(matches))
	gotClasses := make(map[string]string, len(matches))
	for i, m := range matches {
		gotClasses[m[2]] = m[1]
		gotIDs[i] = m[2]
	}

	wantOrder := []string{
		"INT", "RDY", "REV", "IMP1", "IMP2", "R0", "SPC", "REP", "PRP", "Q1", "UNK",
		"DRP", "DON", "MRG", "DEL",
	}
	if !reflect.DeepEqual(gotIDs, wantOrder) {
		t.Fatalf("item order =\n%v\nwant:\n%v", gotIDs, wantOrder)
	}
	if gotClasses["INT"] != "held" || gotClasses["RDY"] != "held" || gotClasses["IMP1"] != "open" || gotClasses["DRP"] != "over" {
		t.Errorf("row classes = %v", gotClasses)
	}
	if !strings.Contains(htmlPage, `<span class="step">?</span>`) {
		t.Error("unknown step did not render as '?'")
	}
	if !strings.Contains(htmlPage, `<td data-label="Detail">merged</td>`) {
		t.Error("INT detail did not strip step prefix and leading separator")
	}
	if !strings.Contains(htmlPage, `<td data-label="Detail">(implementation)</td>`) {
		t.Error("IMP1 detail did not strip step prefix")
	}
}

func mapKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	// Deterministic sorted order.
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}
