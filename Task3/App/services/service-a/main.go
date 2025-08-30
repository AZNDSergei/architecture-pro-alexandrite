package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
)

func tpMust(ctx context.Context, service, endpoint string) *sdktrace.TracerProvider {
	exp, err := otlptracehttp.New(ctx,
		otlptracehttp.WithEndpoint(endpoint),
		otlptracehttp.WithURLPath("/v1/traces"),
		otlptracehttp.WithInsecure(),
	)
	if err != nil {
		log.Fatalf("otlp http exporter: %v", err)
	}
	res, _ := resource.Merge(
		resource.Default(),
		resource.NewWithAttributes(
			semconv.SchemaURL,
			attribute.String("service.name", service),
			attribute.String("service.version", "0.1.0"),
		),
	)
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exp),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	return tp
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	ctx := context.Background()
	endpoint := getenv("OTEL_EXPORTER_OTLP_ENDPOINT", "simplest-collector:4318")
	tp := tpMust(ctx, "svc-a", endpoint)
	defer func() { _ = tp.Shutdown(context.Background()) }()

	httpClient := &http.Client{
		Transport: otelhttp.NewTransport(http.DefaultTransport,
			otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string {
				return r.Method + " " + r.URL.Path
			}),
		),
		Timeout: 5 * time.Second,
	}

	bURL := getenv("B_URL", "http://service-b:8081/b")

	mux := http.NewServeMux()
	mux.Handle("/a", otelhttp.NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sp := trace.SpanFromContext(r.Context()); sp != nil {
			sp.SetAttributes(attribute.String("example.attr", "from-a"))
		}

		req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, bURL, nil)
		resp, err := httpClient.Do(req)
		type out struct {
			Service string `json:"service"`
			Called  string `json:"called"`
			OK      bool   `json:"ok"`
			Error   string `json:"error,omitempty"`
		}
		if err != nil {
			_ = json.NewEncoder(w).Encode(out{Service: "svc-a", Called: bURL, OK: false, Error: err.Error()})
			return
		}
		defer resp.Body.Close()
		_ = json.NewEncoder(w).Encode(out{Service: "svc-a", Called: bURL, OK: resp.StatusCode == 200})
	}), "GET /a", otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string {
		return r.Method + " " + r.URL.Path
	})))

	port := getenv("PORT", "8080")
	log.Printf("[svc-a] :%s -> %s (otlp=%s)", port, bURL, endpoint)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
