package telemetry

import (
	"context"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/jaeger"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"google.golang.org/grpc"
	"google.golang.org/grpc/stats"
)

var (
	HTTPRequests  = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "http_requests_total", Help: "Total number of HTTP requests."}, []string{"service", "method", "route", "status"})
	HTTPDuration  = prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "http_request_duration_seconds", Help: "HTTP request duration in seconds.", Buckets: prometheus.DefBuckets}, []string{"service", "method", "route"})
	GRPCRequests  = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "grpc_requests_total", Help: "Total number of gRPC requests."}, []string{"service", "method", "code"})
	KafkaMessages = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "kafka_messages_total", Help: "Kafka messages processed by the logs service."}, []string{"status"})
)

func Init(service string) {
	prometheus.MustRegister(HTTPRequests, HTTPDuration, GRPCRequests, KafkaMessages)
	prometheus.MustRegister(prometheus.NewBuildInfoCollector())
}

func SetupTracing(service string) func(context.Context) error {
	endpoint := os.Getenv("JAEGER_ENDPOINT")
	if endpoint == "" {
		endpoint = "http://jaeger-collector:14268/api/traces"
	}

	exporter, err := jaeger.New(jaeger.WithCollectorEndpoint(jaeger.WithEndpoint(endpoint)))
	if err != nil {
		log.Printf("failed to initialize Jaeger exporter for %s: %v", service, err)
		return func(context.Context) error { return nil }
	}

	res, err := resource.New(
		context.Background(),
		resource.WithAttributes(semconv.ServiceNameKey.String(service)),
	)
	if err != nil {
		log.Printf("failed to initialize OTEL resource for %s: %v", service, err)
		res = resource.Default()
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	return tp.Shutdown
}

func GinMiddleware(service string) gin.HandlerFunc {
	return func(c *gin.Context) {
		started := time.Now()
		c.Next()
		route := c.FullPath()
		if route == "" {
			route = c.Request.URL.Path
		}
		HTTPRequests.WithLabelValues(service, c.Request.Method, route, strconv.Itoa(c.Writer.Status())).Inc()
		HTTPDuration.WithLabelValues(service, c.Request.Method, route).Observe(time.Since(started).Seconds())
	}
}

func GinTracingMiddleware(service string) gin.HandlerFunc {
	return otelgin.Middleware(service)
}

func UnaryServerInterceptor(service string) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		resp, err := handler(ctx, req)
		code := "OK"
		if err != nil {
			code = "ERROR"
		}
		GRPCRequests.WithLabelValues(service, info.FullMethod, code).Inc()
		return resp, err
	}
}

func TracingServerStatsHandler() stats.Handler {
	return otelgrpc.NewServerHandler()
}

func TracingClientStatsHandler() stats.Handler {
	return otelgrpc.NewClientHandler()
}
