package telemetry

import (
	"context"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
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
