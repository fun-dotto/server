// Package telemetry は OpenTelemetry のトレースとメトリクスを初期化する。
//
// 送信先は標準の環境変数 OTEL_EXPORTER_OTLP_ENDPOINT で指定する。未設定の場合は
// エクスポーターを作らず、ローカル開発やテストで Collector を起動しなくて済むようにする。
// サンプラー（OTEL_TRACES_SAMPLER / OTEL_TRACES_SAMPLER_ARG）や送信間隔
// （OTEL_METRIC_EXPORT_INTERVAL）、リソース属性（OTEL_RESOURCE_ATTRIBUTES。
// deployment.environment.name など）も標準の環境変数で設定する。
package telemetry

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/contrib/instrumentation/runtime"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
)

// Setup はグローバルの TracerProvider・MeterProvider・Propagator を設定する。
// 戻り値の shutdown は未送信のテレメトリを送り切ってから返るため、プロセスの終了前に必ず呼ぶ。
//
// エクスポーターを作らない場合も Propagator は設定する。Cloud Run が付ける traceparent を
// 取り出し、ログを Cloud Run のリクエストのトレースに紐づけるため。
func Setup(ctx context.Context, serviceName string) (shutdown func(context.Context) error, err error) {
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		slog.WarnContext(context.Background(), "opentelemetry error", "error", err)
	}))

	if !exportEnabled() {
		return func(context.Context) error { return nil }, nil
	}

	res, err := newResource(ctx, serviceName)
	if err != nil {
		return nil, err
	}

	traceExporter, err := otlptracegrpc.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("otlptracegrpc.New: %w", err)
	}
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(traceExporter),
		sdktrace.WithResource(res),
	)

	metricExporter, err := otlpmetricgrpc.New(ctx)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("otlpmetricgrpc.New: %w", err), tp.Shutdown(ctx))
	}
	// 累積（cumulative）テンポラリティはエクスポーターの既定。Prometheus の OTLP 受信は累積を前提とし、
	// Cloud Run のリクエストベース課金で定期送信が遅れても、累積値なら次の送信で追いつく。
	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExporter)),
		sdkmetric.WithResource(res),
	)

	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)

	if err := runtime.Start(); err != nil {
		return nil, errors.Join(fmt.Errorf("runtime.Start: %w", err), tp.Shutdown(ctx), mp.Shutdown(ctx))
	}

	return func(ctx context.Context) error {
		return errors.Join(tp.Shutdown(ctx), mp.Shutdown(ctx))
	}, nil
}

func exportEnabled() bool {
	return os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "" ||
		os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") != "" ||
		os.Getenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT") != ""
}

func newResource(ctx context.Context, serviceName string) (*resource.Resource, error) {
	attrs := []attribute.KeyValue{
		semconv.ServiceName(serviceName),
		// Prometheus はインスタンスごとの累積値を service.instance.id で区別する。
		// ないと複数インスタンスのカウンターが同じ系列に混ざり、値が壊れる。
		semconv.ServiceInstanceID(newInstanceID()),
	}
	// デプロイごとに一意なリビジョン名（Cloud Run Service）・実行名（Cloud Run Job）をバージョンとして使う。
	if v := firstEnv("K_REVISION", "CLOUD_RUN_EXECUTION"); v != "" {
		attrs = append(attrs, semconv.ServiceVersion(v))
	}

	// WithFromEnv を後に置き、OTEL_RESOURCE_ATTRIBUTES / OTEL_SERVICE_NAME で上書きできるようにする。
	res, err := resource.New(ctx,
		resource.WithAttributes(attrs...),
		resource.WithFromEnv(),
		resource.WithTelemetrySDK(),
	)
	if err != nil {
		return nil, fmt.Errorf("resource.New: %w", err)
	}
	return res, nil
}

func newInstanceID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

// Handler は受信した HTTP リクエストのスパンとメトリクスを記録する。
// ログにトレースを紐づけるため、logging.Middleware より外側に置く。
func Handler(h http.Handler) http.Handler {
	return otelhttp.NewHandler(h, "http.server",
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string {
			return r.Method + " " + r.URL.Path
		}),
	)
}

// Transport は外部 API 呼び出しのスパンとメトリクスを記録し、トレースを traceparent で伝播する。
func Transport(base http.RoundTripper) http.RoundTripper {
	return otelhttp.NewTransport(base)
}
