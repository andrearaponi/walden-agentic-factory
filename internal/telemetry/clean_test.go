package telemetry_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func postSingleSpan(t *testing.T, col *telemetrytest.Collector, dir string, env map[string]string, opts telemetry.Options, rec telemetry.Record) (*telemetry.Config, map[string]any, string) {
	t.Helper()
	t.Setenv("NO_PROXY", "127.0.0.1")
	e := map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL}
	for k, v := range env {
		e[k] = v
	}
	opts.LookupEnv = makeEnvLookup(e)
	cfg := telemetry.NewConfig(dir, telemetry.ReadSettings(dir, opts), opts)
	if rec.Kind == "" {
		rec.Kind = "span"
	}
	if rec.Name == "" {
		rec.Name = "op"
	}
	if rec.EndNano == 0 {
		rec.StartNano = 1000
		rec.EndNano = 2000
	}
	span := telemetry.ToSpan(rec, 0, 0, cfg)
	if detail := telemetry.Post(context.Background(), "traces", telemetry.Payload("traces", []telemetry.OTLPSpan{span}, cfg), cfg); detail != "" {
		t.Fatalf("Post traces failed: %s", detail)
	}
	reqs := col.Requests()
	lastReq := reqs[len(reqs)-1]
	rawJSON, err := telemetry.MarshalJSONNoEscape(lastReq.Body)
	if err != nil {
		t.Fatal(err)
	}
	spans := col.Spans()
	return cfg, spans[len(spans)-1], string(rawJSON)
}

func postSingleLog(t *testing.T, col *telemetrytest.Collector, dir string, env map[string]string, opts telemetry.Options, rec telemetry.Record) (*telemetry.Config, map[string]any, string) {
	t.Helper()
	t.Setenv("NO_PROXY", "127.0.0.1")
	e := map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": col.URL}
	for k, v := range env {
		e[k] = v
	}
	opts.LookupEnv = makeEnvLookup(e)
	cfg := telemetry.NewConfig(dir, telemetry.ReadSettings(dir, opts), opts)
	rec.Kind = "log"
	if rec.TimeNano == 0 {
		rec.TimeNano = 1000
	}
	if rec.Severity == "" {
		rec.Severity = "INFO"
	}
	logRec := telemetry.ToLog(rec, cfg)
	if detail := telemetry.Post(context.Background(), "logs", telemetry.Payload("logs", []telemetry.OTLPLogRecord{logRec}, cfg), cfg); detail != "" {
		t.Fatalf("Post logs failed: %s", detail)
	}
	reqs := col.Requests()
	lastReq := reqs[len(reqs)-1]
	rawJSON, err := telemetry.MarshalJSONNoEscape(lastReq.Body)
	if err != nil {
		t.Fatal(err)
	}
	logs := col.Logs()
	return cfg, logs[len(logs)-1], string(rawJSON)
}

func TestTelemetry_R4_AC1_MetadataCaptureExcludesContent(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	const marker = "SECRET_CONTENT_MARKER_R4AC1"

	spanRec := telemetry.Record{
		Kind:    "span",
		Name:    "cmd",
		Attrs:   map[string]any{"meta": "ok"},
		Content: map[string]any{"prompt": marker},
	}
	logRec := telemetry.Record{
		Kind:    "log",
		Body:    "msg",
		Attrs:   map[string]any{"meta": "ok"},
		Content: map[string]any{"prompt": marker},
	}

	for _, mode := range []string{"metadata", "", "verbose"} {
		env := map[string]string{}
		if mode != "" {
			env["FACTORY_OTEL_CAPTURE"] = mode
		}
		_, _, spanBody := postSingleSpan(t, col, dir, env, telemetry.Options{}, spanRec)
		if strings.Contains(spanBody, marker) {
			t.Fatalf("capture=%q leaked span content marker in body", mode)
		}
		_, _, logBody := postSingleLog(t, col, dir, env, telemetry.Options{}, logRec)
		if strings.Contains(logBody, marker) {
			t.Fatalf("capture=%q leaked log content marker in body", mode)
		}
	}
}

func TestTelemetry_R4_AC2_FullCaptureExportsContent(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()
	const marker = "FULL_CONTENT_MARKER_R4AC2"

	spanRec := telemetry.Record{
		Kind:    "span",
		Name:    "cmd",
		Attrs:   map[string]any{"meta": "ok"},
		Content: map[string]any{"prompt": marker},
	}
	_, span, _ := postSingleSpan(t, col, dir, map[string]string{
		"FACTORY_OTEL_CAPTURE": "full",
	}, telemetry.Options{}, spanRec)
	spanAttrs := telemetrytest.AttrMap(span["attributes"])
	if spanAttrs["prompt"]["stringValue"] != marker {
		t.Fatalf("full capture span prompt attr = %#v, want %q", spanAttrs["prompt"], marker)
	}

	logRec := telemetry.Record{
		Kind:    "log",
		Body:    "msg",
		Attrs:   map[string]any{"meta": "ok"},
		Content: map[string]any{"prompt": marker},
	}
	_, logItem, _ := postSingleLog(t, col, dir, map[string]string{
		"FACTORY_OTEL_CAPTURE": "full",
	}, telemetry.Options{}, logRec)
	logAttrs := telemetrytest.AttrMap(logItem["attributes"])
	if logAttrs["prompt"]["stringValue"] != marker {
		t.Fatalf("full capture log prompt attr = %#v, want %q", logAttrs["prompt"], marker)
	}
}

func TestTelemetry_R4_AC3_SecretRedaction(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	// Construct secret samples from pieces so no tracked line looks like a real token.
	bearerSecret := "tok_bearer_sample_998877"
	standaloneBearerSecret := "tok_standalone_bearer_445566"
	userInBearer := "zqxuser.bearer_suffix_77"
	ghpSample := "gh" + "p_" + strings.Repeat("aB12", 6)
	ghPatSample := "github_" + "pat_" + strings.Repeat("Xy_9", 6)
	skSample := "sk-" + strings.Repeat("k9M_", 5)
	pemSample := "-----BEGIN " + "PRIVATE KEY-----\nMIIEvQIBADANBgkqhkiG\n-----END " + "PRIVATE KEY-----"
	rsaPemSample := "-----BEGIN " + "RSA PRIVATE KEY-----\nMIIEpAIBAAKCAQEA\n-----END " + "RSA PRIVATE KEY-----"
	userInToken := "gh" + "p_" + "zqxuser" + strings.Repeat("Z9", 8)

	rec := telemetry.Record{
		Kind: "span",
		Name: "secret-test",
		Attrs: map[string]any{
			"bearer":            "Authorization: Bearer " + bearerSecret,
			"bearer_standalone": "sent Bearer " + standaloneBearerSecret,
			"bearer_with_user":  "Bearer " + userInBearer,
			"ghp":               "found " + ghpSample + " here",
			"ghpat":             "found " + ghPatSample + " here",
			"sk":                "found " + skSample + " here",
			"pem":               pemSample,
			"rsapem":            rsaPemSample,
			"kv_quoted":         `passwords="abc12345" secretKey=myval123 api_keys=mykey999 authorizationHeader: myauthval`,
			"kv_empty":          `password="" and passwd=''`,
			"kv_slash":          `secret/foo=keepme`,
			"tokens_ok":         `gen_ai.usage.input_tokens=1500 max_tokens=200 tokenizer=cl100k`,
			"user_in_tok":       userInToken,
			"api_token":         "should-be-redacted-by-attr-name",
			"secret_number":     42,
			"secret_bool":       true,
		},
		Content: map[string]any{
			"body": `{"password": "jsonpw99", "token_type": "secretval"}`,
		},
	}

	_, span, rawBody := postSingleSpan(t, col, dir, map[string]string{
		"FACTORY_OTEL_CAPTURE": "full",
		"USER":                 "zqxuser",
	}, telemetry.Options{OSUser: func() string { return "redacted" }}, rec)

	for _, leaked := range []string{
		bearerSecret, standaloneBearerSecret, userInBearer, "bearer_suffix_77",
		ghpSample, ghPatSample, skSample,
		"MIIEvQIBADANBgkqhkiG", "MIIEpAIBAAKCAQEA",
		"abc12345", "myval123", "mykey999", "myauthval",
		"should-be-redacted-by-attr-name", "jsonpw99", "secretval", userInToken,
	} {
		if strings.Contains(rawBody, leaked) {
			t.Fatalf("body leaked secret %q", leaked)
		}
	}

	attrs := telemetrytest.AttrMap(span["attributes"])
	if attrs["bearer_standalone"]["stringValue"] != "sent Bearer [REDACTED]" {
		t.Fatalf("bearer_standalone = %q, want \"sent Bearer [REDACTED]\"", attrs["bearer_standalone"]["stringValue"])
	}
	if attrs["bearer_with_user"]["stringValue"] != "Bearer [REDACTED]" {
		t.Fatalf("bearer_with_user = %q, want \"Bearer [REDACTED]\" (Bearer must redact before user name)", attrs["bearer_with_user"]["stringValue"])
	}
	if attrs["api_token"]["stringValue"] != "[REDACTED]" {
		t.Fatalf("api_token = %#v, want [REDACTED]", attrs["api_token"])
	}
	if attrs["secret_number"]["intValue"] != "42" {
		t.Fatalf("secret_number = %#v, want intValue 42 preserved", attrs["secret_number"])
	}
	if attrs["secret_bool"]["boolValue"] != true {
		t.Fatalf("secret_bool = %#v, want boolValue true preserved", attrs["secret_bool"])
	}
	if attrs["kv_quoted"]["stringValue"] != `passwords="[REDACTED]" secretKey=[REDACTED] api_keys=[REDACTED] authorizationHeader: [REDACTED]` {
		t.Fatalf("kv_quoted = %q", attrs["kv_quoted"]["stringValue"])
	}
	if attrs["kv_empty"]["stringValue"] != `password="" and passwd=''` {
		t.Fatalf("kv_empty = %q, want empty quotes preserved", attrs["kv_empty"]["stringValue"])
	}
	if attrs["kv_slash"]["stringValue"] != `secret/foo=keepme` {
		t.Fatalf("kv_slash = %q, want non-key-charset path preserved", attrs["kv_slash"]["stringValue"])
	}
	if attrs["tokens_ok"]["stringValue"] != `gen_ai.usage.input_tokens=1500 max_tokens=200 tokenizer=cl100k` {
		t.Fatalf("tokens_ok = %q, want input_tokens/max_tokens/tokenizer preserved", attrs["tokens_ok"]["stringValue"])
	}
	// User named "redacted" must leave [REDACTED] intact.
	if attrs["ghp"]["stringValue"] != "found [REDACTED] here" {
		t.Fatalf("ghp = %q, want [REDACTED] intact even with OSUser=redacted", attrs["ghp"]["stringValue"])
	}
	if telemetry.IsSecretName("secret/foo") {
		t.Fatal("IsSecretName(\"secret/foo\") = true, want false")
	}
	if !telemetry.IsSecretName("passwords") || !telemetry.IsSecretName("secretKey") || !telemetry.IsSecretName("api_keys") {
		t.Fatal("IsSecretName failed on passwords/secretKey/api_keys")
	}
	if telemetry.IsSecretName("tokens") || telemetry.IsSecretName("gen_ai.usage.input_tokens") {
		t.Fatal("IsSecretName matched tokens/input_tokens")
	}
}

func TestTelemetry_R4_AC4_TruncateAt65536UTF8Boundary(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	bigASCII := strings.Repeat("x", 70000)
	// '€' is 3 bytes in UTF-8: 21846 * 3 = 65538 bytes (crosses 65536 mid-rune).
	bigMulti := strings.Repeat("€", 21846)

	rec := telemetry.Record{
		Kind: "span",
		Name: "big",
		Attrs: map[string]any{
			"ascii": bigASCII,
			"multi": bigMulti,
		},
	}
	_, span, _ := postSingleSpan(t, col, dir, nil, telemetry.Options{}, rec)
	attrs := telemetrytest.AttrMap(span["attributes"])

	gotASCII := attrs["ascii"]["stringValue"].(string)
	if len(gotASCII) != 65536 || !utf8.ValidString(gotASCII) {
		t.Fatalf("ascii len=%d valid=%v, want 65536 valid UTF-8", len(gotASCII), utf8.ValidString(gotASCII))
	}
	gotMulti := attrs["multi"]["stringValue"].(string)
	if len(gotMulti) > 65536 || len(gotMulti) != 65535 || !utf8.ValidString(gotMulti) {
		t.Fatalf("multi len=%d valid=%v, want 65535 valid UTF-8", len(gotMulti), utf8.ValidString(gotMulti))
	}
}

func TestTelemetry_R4_AC5_TruncatedBoolAttribute(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	// Span with pre-existing truncated=false must replace (not duplicate) truncated with true.
	_, cutSpan, _ := postSingleSpan(t, col, dir, nil, telemetry.Options{}, telemetry.Record{
		Kind:  "span",
		Name:  "cut",
		Attrs: map[string]any{"big": strings.Repeat("a", 70000), "truncated": false},
	})
	_, uncutSpan, _ := postSingleSpan(t, col, dir, nil, telemetry.Options{}, telemetry.Record{
		Kind:  "span",
		Name:  "uncut",
		Attrs: map[string]any{"small": "hello"},
	})
	// Log with cut 70000-byte body must carry truncated=true without factory.attr.truncated_fields.
	_, cutLog, _ := postSingleLog(t, col, dir, nil, telemetry.Options{}, telemetry.Record{
		Kind: "log",
		Body: strings.Repeat("m", 70000),
	})

	rawAttrs := cutSpan["attributes"].([]any)
	truncCount := 0
	for _, item := range rawAttrs {
		m := item.(map[string]any)
		if m["key"] == "truncated" {
			truncCount++
		}
	}
	if truncCount != 1 {
		t.Fatalf("cut span has %d truncated attributes, want 1 (pre-existing truncated must be replaced)", truncCount)
	}
	cutAttrs := telemetrytest.AttrMap(cutSpan["attributes"])
	if cutAttrs["truncated"]["boolValue"] != true {
		t.Fatalf("cut span truncated = %#v, want true", cutAttrs["truncated"])
	}
	uncutAttrs := telemetrytest.AttrMap(uncutSpan["attributes"])
	if _, exists := uncutAttrs["truncated"]; exists {
		t.Fatalf("uncut span unexpectedly has truncated = %#v", uncutAttrs["truncated"])
	}

	logAttrs := telemetrytest.AttrMap(cutLog["attributes"])
	if logAttrs["truncated"]["boolValue"] != true {
		t.Fatalf("cut log body truncated = %#v, want true", logAttrs["truncated"])
	}
	if _, exists := logAttrs["factory.attr.truncated_fields"]; exists {
		t.Fatalf("cut log body should not set factory.attr.truncated_fields: %#v", logAttrs)
	}
}

func TestTelemetry_R4_AC6_RedactBeforeTruncate(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	tok := "gh" + "p_" + strings.Repeat("X9y8", 10)
	text := strings.Repeat("a", 65519) + " " + tok + " " + strings.Repeat("z", 100)

	_, span, rawBody := postSingleSpan(t, col, dir, nil, telemetry.Options{}, telemetry.Record{
		Kind:  "span",
		Name:  "order",
		Attrs: map[string]any{"payload": text},
	})
	if strings.Contains(rawBody, "gh"+"p_") || strings.Contains(rawBody, "X9y8") {
		t.Fatalf("token leaked across truncation boundary")
	}
	attrs := telemetrytest.AttrMap(span["attributes"])
	got := attrs["payload"]["stringValue"].(string)
	if !strings.Contains(got, "[REDACTED]") {
		t.Fatalf("expected [REDACTED] in payload tail, got tail=%q", got[len(got)-30:])
	}
	if attrs["truncated"]["boolValue"] != true {
		t.Fatalf("expected truncated=true")
	}
}

func TestTelemetry_R4_AC8_FactoryAndHomePathRedaction(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	base := t.TempDir()
	homeDir := filepath.Join(base, "myhome")
	factoryDir := filepath.Join(base, "myfactory")
	for _, d := range []string{homeDir, factoryDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	_, span, rawBody := postSingleSpan(t, col, factoryDir, map[string]string{
		"HOME": homeDir,
	}, telemetry.Options{OSUser: func() string { return "" }}, telemetry.Record{
		Kind: "span",
		Name: "paths",
		Attrs: map[string]any{
			"wt":  factoryDir + "/wt/repo/x",
			"cfg": homeDir + "/.config/x",
		},
	})

	attrs := telemetrytest.AttrMap(span["attributes"])
	if attrs["wt"]["stringValue"] != "<factory>/wt/repo/x" {
		t.Fatalf("wt = %q, want <factory>/wt/repo/x", attrs["wt"]["stringValue"])
	}
	if attrs["cfg"]["stringValue"] != "~/.config/x" {
		t.Fatalf("cfg = %q, want ~/.config/x", attrs["cfg"]["stringValue"])
	}
	if strings.Contains(rawBody, factoryDir) || strings.Contains(rawBody, homeDir) {
		t.Fatalf("raw body leaked factory or home path")
	}
}

func TestTelemetry_R4_AC9_UserNameWholeWordCaseInsensitiveAndPlaceholders(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	_, span, _ := postSingleSpan(t, col, dir, map[string]string{
		"USER":    "zqxuser",
		"LOGNAME": "user",
	}, telemetry.Options{OSUser: func() string { return "factory" }}, telemetry.Record{
		Kind: "span",
		Name: "users",
		Attrs: map[string]any{
			"ls":           "drwx 2 zqxuser staff",
			"caps":         "ZqxUser wrote",
			"plural":       "zqxusers stayed",
			"placeholders": "<user> <factory> [REDACTED] and <User> and user and factory",
		},
	})

	attrs := telemetrytest.AttrMap(span["attributes"])
	if attrs["ls"]["stringValue"] != "drwx 2 <user> staff" {
		t.Fatalf("ls = %q", attrs["ls"]["stringValue"])
	}
	if attrs["caps"]["stringValue"] != "<user> wrote" {
		t.Fatalf("caps = %q", attrs["caps"]["stringValue"])
	}
	if attrs["plural"]["stringValue"] != "zqxusers stayed" {
		t.Fatalf("plural = %q, want whole-word boundary preserved", attrs["plural"]["stringValue"])
	}
	wantPH := "<user> <factory> [REDACTED] and <<user>> and <user> and <user>"
	if attrs["placeholders"]["stringValue"] != wantPH {
		t.Fatalf("placeholders = %q, want %q", attrs["placeholders"]["stringValue"], wantPH)
	}

	// Verify alternation backtracking: when longer punctuation-containing username ("foo-bar")
	// fails trailing word boundary ("foo-barx"), shorter username ("foo") still matches at index 0.
	_, btSpan, _ := postSingleSpan(t, col, dir, map[string]string{
		"USER":    "zqxuser",
		"LOGNAME": "foo-bar",
	}, telemetry.Options{OSUser: func() string { return "foo" }}, telemetry.Record{
		Kind:  "span",
		Name:  "backtrack",
		Attrs: map[string]any{"line": "foo-barx foo-bar xfoo-bar bar-foo"},
	})
	btAttrs := telemetrytest.AttrMap(btSpan["attributes"])
	if got := btAttrs["line"]["stringValue"]; got != "<user>-barx <user> xfoo-bar bar-<user>" {
		t.Fatalf("backtrack line = %q, want \"<user>-barx <user> xfoo-bar bar-<user>\"", got)
	}
}

func TestTelemetry_R4_AC10_ShortUserNameSparedOutsidePaths(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	_, span, _ := postSingleSpan(t, col, dir, map[string]string{
		"USER":    "qz",
		"LOGNAME": "qz",
	}, telemetry.Options{OSUser: func() string { return "qz" }}, telemetry.Record{
		Kind: "span",
		Name: "short-user",
		Attrs: map[string]any{
			"msg":  "qz said hello",
			"path": "/home/qz/x",
		},
	})

	attrs := telemetrytest.AttrMap(span["attributes"])
	if attrs["msg"]["stringValue"] != "qz said hello" {
		t.Fatalf("msg = %q, want qz said hello", attrs["msg"]["stringValue"])
	}
	if attrs["path"]["stringValue"] != "/home/<user>/x" {
		t.Fatalf("path = %q, want /home/<user>/x", attrs["path"]["stringValue"])
	}
}

func TestTelemetry_R4_AC11_UserHomeFolderPatterns(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	base := t.TempDir()
	factoryDir := filepath.Join(base, "fac")
	homeDir := filepath.Join(base, "home", "myown")
	for _, d := range []string{factoryDir, homeDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	_, span, _ := postSingleSpan(t, col, factoryDir, map[string]string{
		"HOME": homeDir,
	}, telemetry.Options{OSUser: func() string { return "" }}, telemetry.Record{
		Kind: "span",
		Name: "user-folders",
		Attrs: map[string]any{
			"linux":   "/home/someone/x",
			"mac":     "/Users/Some.One/y",
			"quoted":  `"/Users/bob"`,
			"flag":    "-I/home/someone/include",
			"nested":  "/srv/home/x",
			"empty":   "/home/",
			"ownhome": homeDir + "/z",
		},
	})

	attrs := telemetrytest.AttrMap(span["attributes"])
	cases := map[string]string{
		"linux":   "/home/<user>/x",
		"mac":     "/Users/<user>/y",
		"quoted":  `"/Users/<user>"`,
		"flag":    "-I/home/<user>/include",
		"nested":  "/srv/home/x",
		"empty":   "/home/",
		"ownhome": "~/z",
	}
	for k, want := range cases {
		if got := attrs[k]["stringValue"]; got != want {
			t.Fatalf("%s = %q, want %q", k, got, want)
		}
	}
}

func TestTelemetry_R4_AC12_DashEncodedFactoryPaths(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	// Include a multi-byte UTF-8 rune ('é') to verify rune-based (not byte-based) Claude dash encoding.
	factoryDir := filepath.Join(t.TempDir(), "fac_café.1")
	if err := os.MkdirAll(factoryDir, 0o755); err != nil {
		t.Fatal(err)
	}
	realFactory, err := filepath.EvalSymlinks(factoryDir)
	if err != nil {
		t.Fatal(err)
	}

	piEncoded := strings.ReplaceAll(strings.TrimPrefix(realFactory, "/"), "/", "-")
	var clBuilder strings.Builder
	for _, r := range realFactory {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			clBuilder.WriteRune(r)
		} else {
			clBuilder.WriteByte('-')
		}
	}
	clEncoded := clBuilder.String()

	_, span, rawBody := postSingleSpan(t, col, factoryDir, nil, telemetry.Options{OSUser: func() string { return "" }}, telemetry.Record{
		Kind: "span",
		Name: "dash-factory",
		Attrs: map[string]any{
			"pi":     "/sessions/--" + piEncoded + "--/s.jsonl",
			"claude": "projects/" + clEncoded + "-wt-repo-x/s.jsonl",
		},
	})

	attrs := telemetrytest.AttrMap(span["attributes"])
	if attrs["pi"]["stringValue"] != "/sessions/--<factory>--/s.jsonl" {
		t.Fatalf("pi = %q, want /sessions/--<factory>--/s.jsonl", attrs["pi"]["stringValue"])
	}
	if attrs["claude"]["stringValue"] != "projects/<factory>-wt-repo-x/s.jsonl" {
		t.Fatalf("claude = %q, want projects/<factory>-wt-repo-x/s.jsonl", attrs["claude"]["stringValue"])
	}
	if strings.Contains(rawBody, piEncoded) || strings.Contains(rawBody, clEncoded) {
		t.Fatalf("raw body leaked dash-encoded factory path")
	}
}

func TestTelemetry_R4_AC13_DashEncodedUserFolders(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	_, span, _ := postSingleSpan(t, col, dir, nil, telemetry.Options{OSUser: func() string { return "" }}, telemetry.Record{
		Kind: "span",
		Name: "dash-users",
		Attrs: map[string]any{
			"pi":      "/s/--Users-alice-dev-x--/f.jsonl",
			"claude":  "projects/-home-bob-dev-x",
			"alnum1":  "a--home-bob-dev",
			"alnum2":  "cmd--Users-alice-proj",
			"notpath": "make-home-page",
		},
	})

	attrs := telemetrytest.AttrMap(span["attributes"])
	cases := map[string]string{
		"pi":      "/s/--Users-<user>-dev-x--/f.jsonl",
		"claude":  "projects/-home-<user>-dev-x",
		"alnum1":  "a--home-<user>-dev",
		"alnum2":  "cmd--Users-<user>-proj",
		"notpath": "make-home-page",
	}
	for k, want := range cases {
		if got := attrs[k]["stringValue"]; got != want {
			t.Fatalf("%s = %q, want %q", k, got, want)
		}
	}
}

func TestTelemetry_R4_AC14_PathsRedactedBeforeUserName(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	base := t.TempDir()
	homeDir := filepath.Join(base, "zqhome")
	factoryDir := filepath.Join(base, "zqhome-factory")
	for _, d := range []string{homeDir, factoryDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	_, span, _ := postSingleSpan(t, col, factoryDir, map[string]string{
		"HOME":    homeDir,
		"USER":    "zqhome",
		"LOGNAME": "factory",
	}, telemetry.Options{OSUser: func() string { return "zqhome" }}, telemetry.Record{
		Kind: "span",
		Name: "order",
		Attrs: map[string]any{
			"home":    homeDir + "/x",
			"factory": factoryDir + "/board",
		},
	})

	attrs := telemetrytest.AttrMap(span["attributes"])
	if attrs["home"]["stringValue"] != "~/x" {
		t.Fatalf("home = %q, want ~/x (no <user>)", attrs["home"]["stringValue"])
	}
	if attrs["factory"]["stringValue"] != "<factory>/board" {
		t.Fatalf("factory = %q, want <factory>/board (no <user>)", attrs["factory"]["stringValue"])
	}
}

func TestTelemetry_R4_AC15_ToolCallCapsAt4096(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	res5000 := "PREFIX_" + strings.Repeat("r", 4993)
	// '€' = 3 bytes; 1366 * 3 = 4098 bytes (crosses 4096).
	argsMulti := strings.Repeat("€", 1366)
	res4000 := strings.Repeat("k", 4000)

	_, span1, _ := postSingleSpan(t, col, dir, map[string]string{
		"FACTORY_OTEL_CAPTURE": "full",
	}, telemetry.Options{}, telemetry.Record{
		Kind: "span",
		Name: "tool1",
		Content: map[string]any{
			"gen_ai.tool.call.result":    res5000,
			"gen_ai.tool.call.arguments": argsMulti,
		},
	})
	_, span2, _ := postSingleSpan(t, col, dir, map[string]string{
		"FACTORY_OTEL_CAPTURE": "full",
	}, telemetry.Options{}, telemetry.Record{
		Kind: "span",
		Name: "tool2",
		Content: map[string]any{
			"gen_ai.tool.call.result": res4000,
		},
	})

	a1 := telemetrytest.AttrMap(span1["attributes"])
	gotRes := a1["gen_ai.tool.call.result"]["stringValue"].(string)
	if len(gotRes) != 4096 || !strings.HasPrefix(gotRes, "PREFIX_") {
		t.Fatalf("result len=%d prefix=%q, want 4096 with PREFIX_", len(gotRes), gotRes[:10])
	}
	gotArgs := a1["gen_ai.tool.call.arguments"]["stringValue"].(string)
	if len(gotArgs) != 4095 || !utf8.ValidString(gotArgs) {
		t.Fatalf("args len=%d valid=%v, want 4095 valid UTF-8", len(gotArgs), utf8.ValidString(gotArgs))
	}

	a2 := telemetrytest.AttrMap(span2["attributes"])
	if got := a2["gen_ai.tool.call.result"]["stringValue"].(string); len(got) != 4000 {
		t.Fatalf("res4000 len=%d, want 4000 whole", len(got))
	}
}

func TestTelemetry_R4_AC16_ThinkingCapAt2048(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	_, span1, _ := postSingleSpan(t, col, dir, map[string]string{
		"FACTORY_OTEL_CAPTURE": "full",
	}, telemetry.Options{}, telemetry.Record{
		Kind: "span",
		Name: "chat1",
		Content: map[string]any{
			"factory.thinking": strings.Repeat("t", 3000),
			"factory.prompt":   strings.Repeat("p", 5000),
		},
	})
	_, span2, _ := postSingleSpan(t, col, dir, map[string]string{
		"FACTORY_OTEL_CAPTURE": "full",
	}, telemetry.Options{}, telemetry.Record{
		Kind: "span",
		Name: "chat2",
		Content: map[string]any{
			"factory.thinking": strings.Repeat("t", 2000),
		},
	})

	a1 := telemetrytest.AttrMap(span1["attributes"])
	if got := len(a1["factory.thinking"]["stringValue"].(string)); got != 2048 {
		t.Fatalf("thinking3000 len=%d, want 2048", got)
	}
	if got := len(a1["factory.prompt"]["stringValue"].(string)); got != 5000 {
		t.Fatalf("prompt5000 len=%d, want 5000 whole", got)
	}
	a2 := telemetrytest.AttrMap(span2["attributes"])
	if got := len(a2["factory.thinking"]["stringValue"].(string)); got != 2000 {
		t.Fatalf("thinking2000 len=%d, want 2000 whole", got)
	}
}

func TestTelemetry_R4_AC17_TruncatedFieldsArray(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	_, cutSpan, _ := postSingleSpan(t, col, dir, map[string]string{
		"FACTORY_OTEL_CAPTURE": "full",
	}, telemetry.Options{}, telemetry.Record{
		Kind: "span",
		Name: "tool",
		Content: map[string]any{
			"gen_ai.tool.call.result":    strings.Repeat("r", 5000),
			"gen_ai.tool.call.arguments": strings.Repeat("a", 100),
		},
	})
	_, uncutSpan, _ := postSingleSpan(t, col, dir, map[string]string{
		"FACTORY_OTEL_CAPTURE": "full",
	}, telemetry.Options{}, telemetry.Record{
		Kind:    "span",
		Name:    "clean",
		Content: map[string]any{"gen_ai.tool.call.arguments": "short"},
	})

	a1 := telemetrytest.AttrMap(cutSpan["attributes"])
	if a1["truncated"]["boolValue"] != true {
		t.Fatalf("truncated = %#v, want true", a1["truncated"])
	}
	arr := a1["factory.attr.truncated_fields"]["arrayValue"].(map[string]any)["values"].([]any)
	if len(arr) != 1 || arr[0].(map[string]any)["stringValue"] != "gen_ai.tool.call.result" {
		t.Fatalf("truncated_fields = %#v, want [gen_ai.tool.call.result]", arr)
	}

	a2 := telemetrytest.AttrMap(uncutSpan["attributes"])
	if _, ok := a2["truncated"]; ok {
		t.Fatal("uncut span should not have truncated")
	}
	if _, ok := a2["factory.attr.truncated_fields"]; ok {
		t.Fatal("uncut span should not have factory.attr.truncated_fields")
	}

	// Log with a cut attribute must also report factory.attr.truncated_fields and truncated=true.
	_, cutLog, _ := postSingleLog(t, col, dir, map[string]string{
		"FACTORY_OTEL_CAPTURE": "full",
	}, telemetry.Options{}, telemetry.Record{
		Kind:    "log",
		Body:    "ok",
		Content: map[string]any{"gen_ai.tool.call.result": strings.Repeat("r", 5000)},
	})
	logAttrs := telemetrytest.AttrMap(cutLog["attributes"])
	if logAttrs["truncated"]["boolValue"] != true {
		t.Fatalf("cut log truncated = %#v, want true", logAttrs["truncated"])
	}
	logArr := logAttrs["factory.attr.truncated_fields"]["arrayValue"].(map[string]any)["values"].([]any)
	if len(logArr) != 1 || logArr[0].(map[string]any)["stringValue"] != "gen_ai.tool.call.result" {
		t.Fatalf("cut log truncated_fields = %#v, want [gen_ai.tool.call.result]", logArr)
	}
}

func TestTelemetry_R4_AC18_OriginalBytesAttributes(t *testing.T) {
	col := telemetrytest.NewCollector(t)
	dir := t.TempDir()

	_, span, _ := postSingleSpan(t, col, dir, map[string]string{
		"FACTORY_OTEL_CAPTURE": "full",
	}, telemetry.Options{}, telemetry.Record{
		Kind: "span",
		Name: "orig-bytes",
		Attrs: map[string]any{
			"big": strings.Repeat("b", 70000),
		},
		Content: map[string]any{
			"gen_ai.tool.call.result":    strings.Repeat("r", 5000),
			"gen_ai.tool.call.arguments": strings.Repeat("a", 100),
			// 2000 runes of '€' (3 UTF-8 bytes each) = 6000 bytes > 2048 cap.
			"factory.thinking": strings.Repeat("€", 2000),
		},
	})

	attrs := telemetrytest.AttrMap(span["attributes"])
	if attrs["factory.attr.gen_ai.tool.call.result.original_bytes"]["intValue"] != "5000" {
		t.Fatalf("result original_bytes = %#v, want \"5000\"", attrs["factory.attr.gen_ai.tool.call.result.original_bytes"])
	}
	if _, exists := attrs["factory.attr.gen_ai.tool.call.arguments.original_bytes"]; exists {
		t.Fatal("uncut arguments should not have original_bytes")
	}
	if attrs["factory.attr.big.original_bytes"]["intValue"] != "70000" {
		t.Fatalf("big original_bytes = %#v, want \"70000\"", attrs["factory.attr.big.original_bytes"])
	}
	if attrs["factory.attr.factory.thinking.original_bytes"]["intValue"] != "6000" {
		t.Fatalf("thinking original_bytes = %#v, want \"6000\" (UTF-8 bytes, not 2000 runes)", attrs["factory.attr.factory.thinking.original_bytes"])
	}

	// Verify truncated_fields is sorted alphabetically: ["big", "factory.thinking", "gen_ai.tool.call.result"].
	rawArr, _ := json.Marshal(attrs["factory.attr.truncated_fields"]["arrayValue"].(map[string]any)["values"])
	wantArr := `[{"stringValue":"big"},{"stringValue":"factory.thinking"},{"stringValue":"gen_ai.tool.call.result"}]`
	if string(rawArr) != wantArr {
		t.Fatalf("truncated_fields = %s, want %s", rawArr, wantArr)
	}
}
