package telemetry

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"time"

	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"

	"github.com/lmittmann/tint" // Adds colors to console logs easily
	slogmulti "github.com/samber/slog-multi"
)

// Config holds telemetry configuration.
type Config struct {
	ServiceName     string            // e.g. "octops-api"
	ServiceVersion  string            // e.g. "0.1.0"
	OTLPEndpoint    string            // e.g. "localhost:4317" (SigNoz) or "api.honeycomb.io"
	Environment     string            // e.g. "development"
	Protocol        string            // "grpc" or "http" (default "grpc")
	HoneycombAPIKey string            // Honeycomb API key (maps to x-honeycomb-team header)
	Insecure        bool              // Use insecure connection (default: false)
	Headers         map[string]string // Custom HTTP/gRPC headers
}

// cleanEndpoint strips http:// or https:// from the endpoint for gRPC
func cleanEndpoint(endpoint string) string {
	endpoint = strings.TrimPrefix(endpoint, "http://")
	endpoint = strings.TrimPrefix(endpoint, "https://")
	return endpoint
}

// Init sets up the global TracerProvider and MeterProvider.
// It automatically dispatches to InitGRPC or InitHTTP based on cfg.Protocol.
// Returns a shutdown function — defer it in main().
func Init(ctx context.Context, cfg Config) (shutdown func(context.Context) error, err error) {
	if strings.ToLower(cfg.Protocol) == "http" {
		return InitHTTP(ctx, cfg)
	}
	return InitGRPC(ctx, cfg)
}

// InitHTTP initializes telemetry using OTLP/HTTP.
func InitHTTP(ctx context.Context, cfg Config) (shutdown func(context.Context) error, err error) {
	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(cfg.ServiceName),
			semconv.ServiceVersion(cfg.ServiceVersion),
			semconv.DeploymentEnvironment(cfg.Environment),
		),
	)
	if err != nil {
		return nil, err
	}

	// Build HTTP Headers map
	headers := make(map[string]string)
	if cfg.HoneycombAPIKey != "" {
		headers["x-honeycomb-team"] = cfg.HoneycombAPIKey
	}
	for k, v := range cfg.Headers {
		headers[k] = v
	}

	// ============================   Trace Exporter =========================
	var traceOpts []otlptracehttp.Option
	traceOpts = append(traceOpts, otlptracehttp.WithEndpoint(cfg.OTLPEndpoint))
	if cfg.Insecure {
		traceOpts = append(traceOpts, otlptracehttp.WithInsecure())
	}
	if len(headers) > 0 {
		traceOpts = append(traceOpts, otlptracehttp.WithHeaders(headers))
	}

	traceExp, err := otlptracehttp.New(ctx, traceOpts...)
	if err != nil {
		return nil, err
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(traceExp, sdktrace.WithBatchTimeout(5*time.Second)),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
	)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	// ============================   Metric Exporter =========================
	var metricOpts []otlpmetrichttp.Option
	metricOpts = append(metricOpts, otlpmetrichttp.WithEndpoint(cfg.OTLPEndpoint))
	if cfg.Insecure {
		metricOpts = append(metricOpts, otlpmetrichttp.WithInsecure())
	}
	if len(headers) > 0 {
		metricOpts = append(metricOpts, otlpmetrichttp.WithHeaders(headers))
	}

	metricExp, err := otlpmetrichttp.New(ctx, metricOpts...)
	if err != nil {
		return nil, err
	}

	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExp, sdkmetric.WithInterval(15*time.Second))),
		sdkmetric.WithResource(res),
	)
	otel.SetMeterProvider(mp)

	// ============================   Log Exporter =========================
	var logOpts []otlploghttp.Option
	logOpts = append(logOpts, otlploghttp.WithEndpoint(cfg.OTLPEndpoint))
	if cfg.Insecure {
		logOpts = append(logOpts, otlploghttp.WithInsecure())
	}
	if len(headers) > 0 {
		logOpts = append(logOpts, otlploghttp.WithHeaders(headers))
	}

	logExp, err := otlploghttp.New(ctx, logOpts...)
	if err != nil {
		return nil, err
	}

	lp := sdklog.NewLoggerProvider(
		sdklog.WithResource(res),
		sdklog.WithProcessor(
			sdklog.NewBatchProcessor(logExp),
		),
	)

	// 2. Handler for colorful Console output
	consoleHandler := tint.NewHandler(os.Stdout, &tint.Options{
		Level:      slog.LevelDebug,
		TimeFormat: time.Kitchen,
	})

	//🔥 Connect slog → OpenTelemetry
	otelHandler := otelslog.NewHandler(
		cfg.ServiceName,
		otelslog.WithLoggerProvider(lp),
	)

	// 3. Combine them using slogmulti (sends logs to BOTH places)
	handler := slogmulti.Fanout(consoleHandler, otelHandler)
	slog.SetDefault(slog.New(handler))

	// ============================   Shutdown =========================
	shutdown = func(ctx context.Context) error {
		var err error

		if e := tp.Shutdown(ctx); e != nil {
			err = e
		}
		if e := mp.Shutdown(ctx); e != nil {
			err = e
		}
		if e := lp.Shutdown(ctx); e != nil {
			err = e
		}

		return err
	}

	slog.Info("OpenTelemetry HTTP initialized", "endpoint", cfg.OTLPEndpoint, "service", cfg.ServiceName)
	return shutdown, nil
}
