package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/fun-dotto/server/internal/shared/telemetry"
)

// Cloud Run が付ける traceparent が、telemetry.Handler を経てログの trace に載ることを検証する。
// エクスポーターを設定しない（OTEL_EXPORTER_OTLP_ENDPOINT が未設定の）場合も載る必要がある。
func TestMiddlewareLogsTrace(t *testing.T) {
	if _, err := telemetry.Setup(context.Background(), "test"); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name        string
		traceparent string
		wantTrace   string
		wantSampled bool
	}{
		{
			name:        "traceparent あり（sampled）",
			traceparent: "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01",
			wantTrace:   "0af7651916cd43dd8448eb211c80319c",
			wantSampled: true,
		},
		{
			name:        "traceparent あり（not sampled）",
			traceparent: "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-00",
			wantTrace:   "0af7651916cd43dd8448eb211c80319c",
			wantSampled: false,
		},
		{
			name: "traceparent なし",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf := captureLog(t)
			h := telemetry.Handler(Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})))
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			if tt.traceparent != "" {
				req.Header.Set("traceparent", tt.traceparent)
			}
			h.ServeHTTP(httptest.NewRecorder(), req)

			var entry map[string]any
			if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
				t.Fatalf("unmarshal log: %v (%s)", err, buf.String())
			}
			gotTrace, _ := entry["logging.googleapis.com/trace"].(string)
			if gotTrace != tt.wantTrace {
				t.Errorf("trace = %q, want %q", gotTrace, tt.wantTrace)
			}
			if tt.wantTrace == "" {
				return
			}
			if entry["logging.googleapis.com/spanId"] == "" {
				t.Error("spanId is empty")
			}
			if got := entry["logging.googleapis.com/trace_sampled"]; got != tt.wantSampled {
				t.Errorf("trace_sampled = %v, want %v", got, tt.wantSampled)
			}
		})
	}
}

// captureLog は slog の既定ロガーを、trace を付与する JSON 形式のロガーに差し替え、テスト終了時に元に戻す。
// slog.SetDefault は log パッケージの出力先とフラグも書き換えるため、log 側も退避して戻す。
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	prevLogger := slog.Default()
	prevWriter, prevFlags := log.Writer(), log.Flags()
	t.Cleanup(func() {
		slog.SetDefault(prevLogger)
		log.SetOutput(prevWriter)
		log.SetFlags(prevFlags)
	})

	var buf bytes.Buffer
	slog.SetDefault(slog.New(&traceHandler{Handler: slog.NewJSONHandler(&buf, nil)}))
	return &buf
}
