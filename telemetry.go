package http

import (
	"net/http"
	"os"

	routing "github.com/go-ozzo/ozzo-routing/v2"
	"github.com/gorilla/mux"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/jaeger"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	tracesdk "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.10.0"
	oteltrace "go.opentelemetry.io/otel/trace"
)

const (
	traceIDHeader = "x-zdm-trace-id"
)

type TelemetryConfig struct {
	Host        string
	Port        string
	ServiceName string
	Trace       oteltrace.Tracer
	Propagators propagation.TextMapPropagator
}

func NewTelemetry(host, port, servicename string) *TelemetryConfig {
	return &TelemetryConfig{
		Host:        host,
		Port:        port,
		ServiceName: servicename,
		Trace:       otel.Tracer(servicename),
	}
}

func (c *TelemetryConfig) InitializeTelemetry() (err error) {

	// Create the Jaeger exporter
	exp, err := jaeger.New(
		jaeger.WithAgentEndpoint(
			jaeger.WithAgentHost(c.Host),
			jaeger.WithAgentPort(c.Port),
		),
	)

	if err != nil {
		return err
	}

	hostname, err := os.Hostname()
	tp := tracesdk.NewTracerProvider(
		// Always be sure to batch in production.
		tracesdk.WithBatcher(exp),
		// Record information about this application in an Resource.
		tracesdk.WithResource(resource.NewWithAttributes(
			semconv.SchemaURL,
			semconv.ServiceNameKey.String(c.ServiceName),
			attribute.String("environment", hostname),
		)),
	)

	// Register our TracerProvider as the global so any imported
	// instrumentation in the future will default to using it.
	otel.SetTracerProvider(tp)

	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	return err
}

/*
Telemetry HTTP Middleware
*/
func (c *TelemetryConfig) TelemetryHttpMiddleWare(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		rw := &responseWriter{
			Status:         http.StatusOK,
			ResponseWriter: w,
		}

		if c.Propagators == nil {
			c.Propagators = otel.GetTextMapPropagator()
		}

		var path string

		cr := mux.CurrentRoute(r)
		if cr != nil {
			path, _ = cr.GetPathTemplate()
		}
		if path == "" {
			path = aggregatePath(r.URL, nil)
		}

		ctx := c.Propagators.Extract(r.Context(), propagation.HeaderCarrier(r.Header))

		opts := []oteltrace.SpanStartOption{
			oteltrace.WithAttributes(semconv.NetAttributesFromHTTPRequest("tcp", r)...),
			oteltrace.WithAttributes(semconv.EndUserAttributesFromHTTPRequest(r)...),
			oteltrace.WithAttributes(semconv.HTTPServerAttributesFromHTTPRequest(c.ServiceName, path, r)...),
			oteltrace.WithSpanKind(oteltrace.SpanKindServer),
		}

		ctx, span := c.Trace.Start(ctx, path, opts...)
		defer span.End()

		if r.URL.Query().Get("marketCode") != "" {
			span.SetAttributes(attribute.String("client.market", r.URL.Query().Get("marketCode")))
		}

		if r.Header.Get("X-Real-IP") != `` {
			span.SetAttributes(attribute.String("net.real.ip", r.Header.Get("X-Real-IP")))
		}

		spanContext := span.SpanContext()
		traceID := spanContext.TraceID()
		if traceID.String() != "" {
			w.Header().Set(traceIDHeader, traceID.String())
		}

		next.ServeHTTP(rw, r.WithContext(ctx))
	})
}

/*
Telemetry Mux Router
*/
func (c *TelemetryConfig) TelemetryMuxMiddleWare() func(http.Handler) http.Handler {
	return c.TelemetryHttpMiddleWare
}

/*
Telemetry Ozoo Router
*/
func (t *TelemetryConfig) TelemetryOzooMiddleWare() routing.Handler {

	if t.Propagators == nil {
		t.Propagators = otel.GetTextMapPropagator()
	}

	return func(c *routing.Context) error {

		rw := &responseWriter{ResponseWriter: c.Response, Status: http.StatusOK}
		c.Response = rw

		path := aggregatePath(c.Request.URL, nil)

		ctx := t.Propagators.Extract(c.Request.Context(), propagation.HeaderCarrier(c.Request.Header))

		opts := []oteltrace.SpanStartOption{
			oteltrace.WithAttributes(semconv.NetAttributesFromHTTPRequest("tcp", c.Request)...),
			oteltrace.WithAttributes(semconv.EndUserAttributesFromHTTPRequest(c.Request)...),
			oteltrace.WithAttributes(semconv.HTTPServerAttributesFromHTTPRequest(t.ServiceName, path, c.Request)...),
			oteltrace.WithSpanKind(oteltrace.SpanKindServer),
		}

		ctx, span := t.Trace.Start(ctx, path, opts...)
		defer span.End()

		// pass the span through the request context
		c.Request = c.Request.WithContext(ctx)

		return c.Next()

	}
}

func (t *TelemetryConfig) WithTelemetryOzooWrapper(url string, handler routing.Handler) routing.Handler {

	if t.Propagators == nil {
		t.Propagators = otel.GetTextMapPropagator()
	}

	return func(c *routing.Context) error {
		rw := &responseWriter{ResponseWriter: c.Response, Status: http.StatusOK}
		c.Response = rw

		ctx := t.Propagators.Extract(c.Request.Context(), propagation.HeaderCarrier(c.Request.Header))

		opts := []oteltrace.SpanStartOption{
			oteltrace.WithAttributes(semconv.NetAttributesFromHTTPRequest("tcp", c.Request)...),
			oteltrace.WithAttributes(semconv.EndUserAttributesFromHTTPRequest(c.Request)...),
			oteltrace.WithAttributes(semconv.HTTPServerAttributesFromHTTPRequest(t.ServiceName, url, c.Request)...),
			oteltrace.WithSpanKind(oteltrace.SpanKindServer),
		}

		ctx, span := t.Trace.Start(ctx, url, opts...)
		defer span.End()

		// pass the span through the request context
		c.Request = c.Request.WithContext(ctx)

		return handler(c)
	}
}
