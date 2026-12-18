package logging

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

const maxLoggedBodyBytes = 4096

// Transport は外部 API 呼び出しをログに出す http.RoundTripper。
// 上流が 4xx/5xx を返した場合はレスポンス本文もログに含める。
// trace の伝播は telemetry.Transport が行う。
type Transport struct {
	Base http.RoundTripper
}

// WrapClient は client の Transport を Transport で包む。
func WrapClient(client *http.Client) *http.Client {
	base := client.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	client.Transport = &Transport{Base: base}
	return client
}

func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx := req.Context()

	start := time.Now()
	resp, err := t.Base.RoundTrip(req)
	latency := slog.String("latency", fmt.Sprintf("%.6fs", time.Since(start).Seconds()))
	target := req.Method + " " + req.URL.String()

	if err != nil {
		slog.ErrorContext(ctx, "upstream request failed: "+target, latency, slog.String("error", err.Error()))
		return nil, err
	}

	attrs := []any{latency, slog.Int("status", resp.StatusCode)}
	level := slog.LevelDebug
	if resp.StatusCode >= http.StatusBadRequest {
		level = slog.LevelWarn
		if resp.StatusCode >= http.StatusInternalServerError {
			level = slog.LevelError
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxLoggedBodyBytes))
		resp.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(body), resp.Body), resp.Body}
		if readErr == nil {
			attrs = append(attrs, slog.String("responseBody", string(body)))
		}
	}
	slog.Log(ctx, level, fmt.Sprintf("upstream %s -> %d", target, resp.StatusCode), attrs...)
	return resp, nil
}
