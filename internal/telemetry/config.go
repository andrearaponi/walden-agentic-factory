package telemetry

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	skill "github.com/andrearaponi/walden-agentic-factory"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

const (
	// Name is the default service.name, telemetry.sdk.name, and scope name.
	Name = "walden-agentic-factory"
	// SourceEvents is the spool file name under state/telemetry/.
	SourceEvents = "events.jsonl"
	// Redacted is the placeholder for redacted secrets.
	Redacted = "[REDACTED]"
	// MaxText is the default UTF-8 byte cap for exported text.
	MaxText = 65536
	// BatchRecords is the maximum number of records per batch request.
	BatchRecords = 500
	// BatchBytes is the maximum content weight per batch request.
	BatchBytes = 4 * 1024 * 1024
	// DefaultTimeoutMS is the default HTTP timeout in milliseconds.
	DefaultTimeoutMS = 10000
)

// Pair is one parsed key=value entry from comma-separated OTel settings.
type Pair struct {
	Key   string
	Value string
}

// BasicCredentials holds parsed URL userinfo credentials.
type BasicCredentials struct {
	User     string
	Password string
}

// Options carries injectable seams for deterministic offline testing.
type Options struct {
	LookupEnv  func(string) (string, bool)
	OSUser     func() string
	OS         string
	Arch       string
	Version    string
	Now        func() time.Time
	Zone       *time.Location
	HTTPClient *http.Client
	Sources    []Source
	// Resolved, when set, is what ExportPass sends with, without reading the
	// settings again: the choice that was checked is the choice that is sent.
	Resolved *Settings
	// sending is set by SendSettings: a worker's command then reads the
	// settings that it may send with.
	sending    bool
	BeforeLock func()
	AfterLock  func()
}

// Settings holds the eight OpenTelemetry settings plus ROUND from factory.env.
type Settings struct {
	Endpoint           string
	Headers            string
	Compression        string
	Timeout            string
	ServiceName        string
	ResourceAttributes string
	SDKDisabled        string
	Capture            string
	Round              string
	// Off says why the records of the round turned telemetry off.
	Off string
}

// Config holds the resolved configuration built once for an enabled run.
type Config struct {
	Factory       string
	RealFactory   string
	Settings      Settings
	Version       string
	OS            string
	Arch          string
	CaptureFull   bool
	Gzip          bool
	TimeoutMS     int
	Headers       []Pair
	RoundName     string
	RoundID       string
	EndpointError string
	ShownEndpoint string
	BasicAuth     *BasicCredentials
	SecretValues  []string
	Cleaner       *Cleaner
	ServiceName   string
	ResourcePairs []Pair
	Resource      []OTLPAttr
	HTTPClient    *http.Client

	baseURL *url.URL
}

func resolveFactoryDirs(factoryDir string) (absDir, realDir string) {
	absDir, err := filepath.Abs(factoryDir)
	if err != nil {
		absDir = filepath.Clean(factoryDir)
	}
	realDir, err = filepath.EvalSymlinks(absDir)
	if err != nil {
		realDir = absDir
	}
	return absDir, realDir
}

// ReadSettings returns the eight OTel settings of the command, as
// round.Folder.TelemetrySettings gives them, and ROUND from factory.env only.
func ReadSettings(factoryDir string, opts Options) Settings {
	lookup, folder := settingsSource(factoryDir, opts)
	settings := folder.TelemetrySettings(lookup, opts.sending)
	values := settings.Values
	return Settings{
		Endpoint:           values["OTEL_EXPORTER_OTLP_ENDPOINT"],
		Headers:            values["OTEL_EXPORTER_OTLP_HEADERS"],
		Compression:        values["OTEL_EXPORTER_OTLP_COMPRESSION"],
		Timeout:            values["OTEL_EXPORTER_OTLP_TIMEOUT"],
		ServiceName:        values["OTEL_SERVICE_NAME"],
		ResourceAttributes: values["OTEL_RESOURCE_ATTRIBUTES"],
		SDKDisabled:        values["OTEL_SDK_DISABLED"],
		Capture:            values["FACTORY_OTEL_CAPTURE"],
		Round:              folder.Setting("ROUND"),
		Off:                settings.Off,
	}
}

func settingsSource(factoryDir string, opts Options) (func(string) (string, bool), *round.Folder) {
	lookup := opts.LookupEnv
	if lookup == nil {
		lookup = os.LookupEnv
	}
	absDir, realDir := resolveFactoryDirs(factoryDir)
	return lookup, &round.Folder{Dir: absDir, RealDir: realDir}
}

// DisabledReason returns "" when telemetry is enabled, or a short reason when disabled.
func DisabledReason(s Settings) string {
	if s.Off != "" {
		return s.Off
	}
	if strings.EqualFold(strings.TrimSpace(s.SDKDisabled), "true") {
		return "OTEL_SDK_DISABLED is true"
	}
	if strings.TrimSpace(s.Endpoint) == "" {
		return "OTEL_EXPORTER_OTLP_ENDPOINT is not set"
	}
	return ""
}

// ParsePairs parses comma-separated key=value pairs with percent-decoding
// (keeping '+' literal and leaving malformed '%' verbatim).
func ParsePairs(text string) []Pair {
	var pairs []Pair
	for _, part := range strings.Split(text, ",") {
		key, val, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		key = unquotePercent(strings.TrimSpace(key))
		val = unquotePercent(strings.TrimSpace(val))
		if key != "" {
			pairs = append(pairs, Pair{Key: key, Value: val})
		}
	}
	return pairs
}

func unquotePercent(s string) string {
	if !strings.ContainsRune(s, '%') {
		return s
	}
	var out []byte
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			hi, ok1 := hexVal(s[i+1])
			lo, ok2 := hexVal(s[i+2])
			if ok1 && ok2 {
				out = append(out, hi<<4|lo)
				i += 2
				continue
			}
		}
		out = append(out, s[i])
	}
	return string(out)
}

func hexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

func currentOSUser() string {
	u, err := user.Current()
	if err != nil {
		return ""
	}
	return u.Username
}

// NewConfig builds the resolved export configuration from Settings and Options.
func NewConfig(factoryDir string, s Settings, opts Options) *Config {
	lookup := opts.LookupEnv
	if lookup == nil {
		lookup = os.LookupEnv
	}
	osUserFn := opts.OSUser
	if osUserFn == nil {
		osUserFn = currentOSUser
	}

	absDir, realDir := resolveFactoryDirs(factoryDir)

	ver := opts.Version
	if ver == "" {
		ver = skill.Version()
	}
	osName := opts.OS
	if osName == "" {
		osName = runtime.GOOS
	}
	archName := opts.Arch
	if archName == "" {
		archName = runtime.GOARCH
	}

	cfg := &Config{
		Factory:       absDir,
		RealFactory:   realDir,
		Settings:      s,
		Version:       ver,
		OS:            strings.ToLower(osName),
		Arch:          archName,
		CaptureFull:   s.Capture == "full",
		Gzip:          strings.ToLower(strings.TrimSpace(s.Compression)) != "none",
		TimeoutMS:     parseTimeoutMS(s.Timeout),
		Headers:       ParsePairs(s.Headers),
		RoundName:     s.Round,
		RoundID:       RoundID(realDir, s.Round),
		ServiceName:   strings.TrimSpace(s.ServiceName),
		ResourcePairs: ParsePairs(s.ResourceAttributes),
		HTTPClient:    opts.HTTPClient,
	}

	var password string
	endpoint := strings.TrimSpace(s.Endpoint)
	if u, err := url.Parse(endpoint); err != nil {
		cfg.EndpointError = "endpoint: not a valid URL"
	} else {
		scheme := strings.ToLower(u.Scheme)
		if scheme != "http" && scheme != "https" {
			cfg.EndpointError = "endpoint: scheme must be http or https"
		} else if u.Host == "" {
			cfg.EndpointError = "endpoint: not a valid URL"
		}
		if u.User != nil {
			pw, _ := u.User.Password()
			password = pw
			cfg.BasicAuth = &BasicCredentials{
				User:     u.User.Username(),
				Password: pw,
			}
		}
		cfg.ShownEndpoint = fmt.Sprintf("%s://%s%s", scheme, u.Host, u.Path)
		base := *u
		base.Scheme = scheme
		base.User = nil
		base.Fragment = ""
		base.Path = strings.TrimRight(base.Path, "/")
		cfg.baseURL = &base
	}

	secretSet := map[string]struct{}{}
	for _, h := range cfg.Headers {
		if utf8.RuneCountInString(h.Value) >= 8 {
			secretSet[h.Value] = struct{}{}
		}
	}
	if password != "" && utf8.RuneCountInString(password) >= 8 {
		secretSet[password] = struct{}{}
	}
	cfg.SecretValues = make([]string, 0, len(secretSet))
	for v := range secretSet {
		cfg.SecretValues = append(cfg.SecretValues, v)
	}
	sort.Slice(cfg.SecretValues, func(i, j int) bool {
		li, lj := utf8.RuneCountInString(cfg.SecretValues[i]), utf8.RuneCountInString(cfg.SecretValues[j])
		if li != lj {
			return li > lj
		}
		return cfg.SecretValues[i] < cfg.SecretValues[j]
	})

	homeDir, _ := lookup("HOME")
	envUser, _ := lookup("USER")
	envLogname, _ := lookup("LOGNAME")
	userNames := []string{envUser, envLogname, osUserFn()}
	cfg.Cleaner = NewCleaner(absDir, realDir, homeDir, userNames, cfg.SecretValues)
	cfg.Resource = cfg.buildResource()
	return cfg
}

func parseTimeoutMS(raw string) int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DefaultTimeoutMS
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] < '0' || trimmed[i] > '9' {
			return DefaultTimeoutMS
		}
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil || n <= 0 {
		return DefaultTimeoutMS
	}
	return n
}

// URL builds the OTLP signal URL (<base>/v1/<signal>) without userinfo or fragment.
func (c *Config) URL(signal string) string {
	if c.baseURL == nil {
		return ""
	}
	u := *c.baseURL
	u.Path = c.baseURL.Path + "/v1/" + signal
	return u.String()
}

var hostArchMap = map[string]string{
	"x86_64":  "amd64",
	"amd64":   "amd64",
	"aarch64": "arm64",
	"arm64":   "arm64",
	"386":     "x86",
	"i386":    "x86",
	"i686":    "x86",
	"x86":     "x86",
	"arm":     "arm32",
	"armv7l":  "arm32",
	"ppc64":   "ppc64",
	"ppc64le": "ppc64",
	"s390x":   "s390x",
}

// HostArch maps a platform architecture name to the OpenTelemetry host.arch value.
func HostArch(arch string) string {
	lower := strings.ToLower(strings.TrimSpace(arch))
	if mapped, ok := hostArchMap[lower]; ok {
		return mapped
	}
	return lower
}

// BaseCommit reads the 7-to-40 hex product-commit token from <factoryDir>/state/origin.
func BaseCommit(factoryDir string) string {
	data, err := os.ReadFile(filepath.Join(factoryDir, "state", "origin"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		rest, ok := strings.CutPrefix(line, "product-commit:")
		if !ok {
			continue
		}
		rest = strings.TrimLeft(rest, " \t")
		end := strings.IndexAny(rest, " \t\r\n,")
		word := rest
		if end >= 0 {
			word = rest[:end]
		}
		if isHexCommit(word) {
			return word
		}
		return ""
	}
	return ""
}

func isHexCommit(s string) bool {
	if len(s) < 7 || len(s) > 40 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func (c *Config) buildResource() []OTLPAttr {
	type entry struct {
		value string
		dirty bool
	}
	var order []string
	merged := map[string]entry{}
	set := func(k, v string, dirty bool) {
		if _, exists := merged[k]; !exists {
			order = append(order, k)
		}
		merged[k] = entry{value: v, dirty: dirty}
	}

	pairKeys := map[string]bool{}
	for _, p := range c.ResourcePairs {
		pairKeys[p.Key] = true
	}

	// 1. Default service.name
	set("service.name", Name, false)

	// 2. Detected attributes (computed, not cleaned)
	set("service.version", c.Version, false)
	set("telemetry.sdk.name", Name, false)
	set("telemetry.sdk.language", "go", false)
	set("telemetry.sdk.version", c.Version, false)
	if !pairKeys["deployment.environment.name"] && !pairKeys["deployment.environment"] {
		set("deployment.environment.name", "local", false)
	}
	if c.OS != "" {
		set("os.type", c.OS, false)
	}
	if arch := HostArch(c.Arch); arch != "" {
		set("host.arch", arch, false)
	}
	if commit := BaseCommit(c.Factory); commit != "" {
		set("factory.base_commit", commit, false)
	}

	// 3. OTEL_RESOURCE_ATTRIBUTES pairs
	for _, p := range c.ResourcePairs {
		set(p.Key, p.Value, true)
	}

	// 4. OTEL_SERVICE_NAME overrides resource attributes
	if c.ServiceName != "" {
		set("service.name", c.ServiceName, true)
	}

	// 5. factory.round.id (never overridden) and factory.round.name
	set("factory.round.id", c.RoundID, false)
	if c.RoundName != "" {
		set("factory.round.name", c.RoundName, true)
	}

	attrs := make([]OTLPAttr, 0, len(order))
	for _, k := range order {
		e := merged[k]
		val := e.value
		if e.dirty {
			if c.Cleaner.IsSecretName(k) {
				val = Redacted
			} else {
				val, _, _ = c.Cleaner.Clean(val, MaxText)
			}
		}
		attrs = append(attrs, OTLPAttr{Key: k, Value: OTLPValue{StringValue: strPtr(val)}})
	}
	return attrs
}
