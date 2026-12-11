package telemetry

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// Post marshals payload as compact OTLP JSON, optionally gzips it, and sends an
// HTTP POST to <endpoint>/v1/<signal>. It returns "" on HTTP 2xx or a sanitized
// one-line failure detail without echoing URLs, headers, or bodies.
func Post(ctx context.Context, signal string, payload any, cfg *Config) string {
	data, err := MarshalJSONNoEscape(payload)
	if err != nil {
		return fmt.Sprintf("%s: %s", signal, err.Error())
	}

	var compressed bool
	if cfg.Gzip {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		zw.ModTime = time.Unix(0, 0)
		if _, err := zw.Write(data); err != nil {
			return fmt.Sprintf("%s: %s", signal, err.Error())
		}
		if err := zw.Close(); err != nil {
			return fmt.Sprintf("%s: %s", signal, err.Error())
		}
		data = buf.Bytes()
		compressed = true
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.URL(signal), bytes.NewReader(data))
	if err != nil {
		return fmt.Sprintf("%s: invalid request", signal)
	}
	req.Header.Set("Content-Type", "application/json")
	if compressed {
		req.Header.Set("Content-Encoding", "gzip")
	}

	hasAuth := false
	for _, h := range cfg.Headers {
		req.Header.Set(h.Key, h.Value)
		if strings.EqualFold(h.Key, "authorization") {
			hasAuth = true
		}
	}
	if cfg.BasicAuth != nil && !hasAuth {
		token := base64.StdEncoding.EncodeToString([]byte(cfg.BasicAuth.User + ":" + cfg.BasicAuth.Password))
		req.Header.Set("Authorization", "Basic "+token)
	}

	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{
			Timeout: time.Duration(cfg.TimeoutMS) * time.Millisecond,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		if isTimeoutErr(err) {
			return fmt.Sprintf("%s: timed out after %d ms", signal, cfg.TimeoutMS)
		}
		return fmt.Sprintf("%s: %s", signal, describeNetError(err))
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 65536))
	_ = resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return ""
	}
	return fmt.Sprintf("%s: HTTP %d", signal, resp.StatusCode)
}

func isTimeoutErr(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func describeNetError(err error) string {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return strings.ToLower(errno.Error())
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Err != nil {
		return strings.ToLower(opErr.Err.Error())
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		return urlErr.Err.Error()
	}
	return err.Error()
}
