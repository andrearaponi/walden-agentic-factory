package telemetry_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func independentSHA(input string, size int) string {
	sum := sha256.Sum256([]byte(input))
	out := hex.EncodeToString(sum[:])[:size]
	if strings.Trim(out, "0") == "" {
		out = out[:len(out)-1] + "1"
	}
	return out
}

func makeEnvLookup(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func TestTelemetry_R3_AC1_RoundIDRealPathAndSymlink(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	base := t.TempDir()
	realDir := filepath.Join(base, "real-factory")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realDir, "factory.env"), []byte("ROUND=r-alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(base, "link-factory")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatal(err)
	}

	resolvedReal, err := filepath.EvalSymlinks(realDir)
	if err != nil {
		t.Fatal(err)
	}
	want := independentSHA("walden-agentic-factory/round\x00"+resolvedReal+"\x00r-alpha", 16)

	col := telemetrytest.NewCollector(t)
	opts := telemetry.Options{
		LookupEnv: makeEnvLookup(map[string]string{
			"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
		}),
	}

	cfgReal := telemetry.NewConfig(realDir, telemetry.ReadSettings(realDir, opts), opts)
	cfgLink := telemetry.NewConfig(linkDir, telemetry.ReadSettings(linkDir, opts), opts)

	if detail := telemetry.Post(context.Background(), "traces", telemetry.Payload("traces", []any{}, cfgReal), cfgReal); detail != "" {
		t.Fatalf("post real failed: %s", detail)
	}
	if detail := telemetry.Post(context.Background(), "traces", telemetry.Payload("traces", []any{}, cfgLink), cfgLink); detail != "" {
		t.Fatalf("post link failed: %s", detail)
	}

	reqs := col.Requests()
	if len(reqs) != 2 {
		t.Fatalf("got %d requests, want 2", len(reqs))
	}
	gotReal := telemetrytest.ResourceAttrs(reqs[0])["factory.round.id"]
	gotLink := telemetrytest.ResourceAttrs(reqs[1])["factory.round.id"]
	if gotReal != want || gotLink != want {
		t.Fatalf("round ids real=%q link=%q, want %q", gotReal, gotLink, want)
	}
}

func TestTelemetry_R3_AC2_RoundIDDistinctPerFolder(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	base := t.TempDir()
	dirA := filepath.Join(base, "factory-one")
	dirB := filepath.Join(base, "factory-two")
	for _, d := range []string{dirA, dirB} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "factory.env"), []byte("ROUND=same-round\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	col := telemetrytest.NewCollector(t)
	opts := telemetry.Options{
		LookupEnv: makeEnvLookup(map[string]string{
			"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
		}),
	}
	cfgA := telemetry.NewConfig(dirA, telemetry.ReadSettings(dirA, opts), opts)
	cfgB := telemetry.NewConfig(dirB, telemetry.ReadSettings(dirB, opts), opts)
	if detail := telemetry.Post(context.Background(), "traces", telemetry.Payload("traces", []any{}, cfgA), cfgA); detail != "" {
		t.Fatal(detail)
	}
	if detail := telemetry.Post(context.Background(), "traces", telemetry.Payload("traces", []any{}, cfgB), cfgB); detail != "" {
		t.Fatal(detail)
	}

	reqs := col.Requests()
	idA := telemetrytest.ResourceAttrs(reqs[0])["factory.round.id"]
	idB := telemetrytest.ResourceAttrs(reqs[1])["factory.round.id"]
	if idA == "" || idB == "" || idA == idB {
		t.Fatalf("expected distinct non-empty round IDs, got A=%q B=%q", idA, idB)
	}
}

func TestTelemetry_R3_AC3_RoundIDContainsNoFolderName(t *testing.T) {
	t.Setenv("NO_PROXY", "127.0.0.1")
	dir := filepath.Join(t.TempDir(), "distinctive-secret-folder-xyz987")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte("ROUND=r-plain\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	col := telemetrytest.NewCollector(t)
	opts := telemetry.Options{
		LookupEnv: makeEnvLookup(map[string]string{
			"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL,
		}),
	}
	cfg := telemetry.NewConfig(dir, telemetry.ReadSettings(dir, opts), opts)
	if detail := telemetry.Post(context.Background(), "traces", telemetry.Payload("traces", []any{}, cfg), cfg); detail != "" {
		t.Fatal(detail)
	}

	got := telemetrytest.ResourceAttrs(col.Requests()[0])["factory.round.id"]
	if !regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(got) {
		t.Fatalf("round id %q does not match 16 lowercase hex", got)
	}
	if strings.Contains(got, "/") || strings.Contains(got, "distinctive") || strings.Contains(got, "xyz987") {
		t.Fatalf("round id %q leaked path component", got)
	}
}

func TestTelemetry_R3_AC4_ItemTraceIDDeterministic(t *testing.T) {
	rid := telemetry.RoundID("/tmp/example-factory", "r1")
	tA1 := telemetry.TraceID(rid, "A")
	tA2 := telemetry.TraceID(rid, "A")
	tB := telemetry.TraceID(rid, "B")
	wantA := independentSHA("trace\x00"+rid+"\x00A", 32)
	wantB := independentSHA("trace\x00"+rid+"\x00B", 32)

	if tA1 != wantA || tA2 != wantA {
		t.Fatalf("item A trace IDs = (%q, %q), want %q", tA1, tA2, wantA)
	}
	if tB != wantB || tB == tA1 {
		t.Fatalf("item B trace ID = %q, want %q != %q", tB, wantB, tA1)
	}
}

func TestTelemetry_R3_AC5_RoundTraceIDDeterministic(t *testing.T) {
	rid := telemetry.RoundID("/tmp/example-factory", "r1")
	r1 := telemetry.TraceID(rid, "")
	r2 := telemetry.TraceID(rid, "")
	itemA := telemetry.TraceID(rid, "A")
	want := independentSHA("trace\x00"+rid, 32)

	if r1 != want || r2 != want {
		t.Fatalf("round trace IDs = (%q, %q), want %q", r1, r2, want)
	}
	if r1 == itemA {
		t.Fatalf("round trace ID %q equals item A trace ID", r1)
	}
}

func TestTelemetry_R3_AC6_HexFormatAndNonZero(t *testing.T) {
	hex32 := regexp.MustCompile(`^[0-9a-f]{32}$`)
	hex16 := regexp.MustCompile(`^[0-9a-f]{16}$`)
	zeros32 := strings.Repeat("0", 32)
	zeros16 := strings.Repeat("0", 16)

	for _, roundName := range []string{"", "r1", "wf-test"} {
		rid := telemetry.RoundID("/factory/"+roundName, roundName)
		if !hex16.MatchString(rid) || rid == zeros16 || !telemetry.ValidHex16(rid) {
			t.Fatalf("invalid round id %q", rid)
		}
		for _, item := range []string{"", "A", "B", "X"} {
			tid := telemetry.TraceID(rid, item)
			if !hex32.MatchString(tid) || tid == zeros32 || !telemetry.ValidHex32(tid) {
				t.Fatalf("invalid trace id %q", tid)
			}
			sid := telemetry.ItemSpanID(rid, item)
			if !hex16.MatchString(sid) || sid == zeros16 || !telemetry.ValidHex16(sid) {
				t.Fatalf("invalid item span id %q", sid)
			}
		}
		rsid := telemetry.RoundSpanID(rid)
		if !hex16.MatchString(rsid) || rsid == zeros16 || !telemetry.ValidHex16(rsid) {
			t.Fatalf("invalid round span id %q", rsid)
		}
		for _, off := range []int64{0, 1, 4096} {
			dsid := telemetry.DerivedSpanID("events.jsonl", 0, off)
			if !hex16.MatchString(dsid) || dsid == zeros16 || !telemetry.ValidHex16(dsid) {
				t.Fatalf("invalid derived span id %q", dsid)
			}
		}
	}

	// Verify ValidHex16 / ValidHex32 reject all-zero and malformed values.
	if telemetry.ValidHex16(zeros16) || telemetry.ValidHex16("ABCDEF0123456789") || telemetry.ValidHex16("short") {
		t.Fatal("ValidHex16 accepted invalid input")
	}
	if telemetry.ValidHex32(zeros32) || telemetry.ValidHex32("ABCDEF0123456789abcdef0123456789") || telemetry.ValidHex32("short") {
		t.Fatal("ValidHex32 accepted invalid input")
	}

	// Verify all-zero SHA prefix guard (SHA-256 of "613063" starts with "00000" or test size=1 on a hash starting with '0').
	// Find an input whose SHA-256 starts with '0' so size=1 exercises the all-zero -> '1' replacement deterministically.
	// SHA-256("10") = 4a44dc... ; SHA-256("4") = 4b2277... ; SHA-256("13") = 3fdba3... ; SHA-256("36") = 5ef6... ;
	// Let's test small integers to find one with leading '0' hex char.
	found := false
	for i := 0; i < 100; i++ {
		s := string(rune('a' + i))
		sum := sha256.Sum256([]byte(s))
		if hex.EncodeToString(sum[:])[0] == '0' {
			got := telemetry.SHA(s, 1)
			if got != "1" {
				t.Fatalf("SHA(%q, 1) = %q, want \"1\" (all-zero guard)", s, got)
			}
			found = true
			break
		}
	}
	if !found {
		t.Fatal("failed to find sample with leading zero hex nibble")
	}
}
