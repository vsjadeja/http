package http

import (
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/vsjadeja/http/retryablehttp"
	zmmetric "github.com/vsjadeja/metric"
	"go.opentelemetry.io/otel"
)

const (
	extHttpRequestsCount    = "external_http_requests_total"
	extHttpRequestsDuration = "external_http_request_duration_seconds"
	httpRequestsCount       = "http_requests_total"
	httpRequestsDuration    = "http_request_duration_seconds"
)

var (
	c = Config{
		Prefix:        zmmetric.Namespace,
		Buckets:       zmmetric.TimeBucketsMedium,
		GroupedStatus: false,
	}
	mc              = newPrometheusVecClient(c, nil)
	metricInitiated = false
	tracer          = otel.Tracer("http")
)

type MiddleWareSetting struct {
	AggregateGetMethodPath     bool
	AggregatePostMethodPath    bool
	AggregateHeadMethodPath    bool
	AggregateDeleteMethodPath  bool
	AggregatePutMethodPath     bool
	AggregateStatusCode404Path bool
	AggregateExcludeUrls       []string
	CustomMetricsURL           string
	AggregatePathFunc          AggregatePathFunc
}

type AggregatePathFunc func(url *url.URL, excludeUrls []string) string

// PrometheusVecClient specifies the metrics that is going to be generated for Client
type prometheusVecClient struct {
	HttpRequestCounter   *prometheus.CounterVec
	httpRequestHistogram *prometheus.HistogramVec
	Reg                  *prometheus.Registry
}

// Buckets Works for wide range of systems because provides near-logarithmic buckets distribution.
var Buckets = []float64{0.001, 0.005, 0.015, 0.05, 0.1, 0.25, 0.5, 0.75, 1, 1.5, 2, 3.5, 5}

// newPrometheusVecClient Register prometheus Metrics for Client
func newPrometheusVecClient(cfg Config, reg prometheus.Registerer) *prometheusVecClient {

	// If no registerer then set the default one.
	if reg == nil {
		reg = prometheus.DefaultRegisterer
	}
	//Create Metrics with below configuration options.
	m := &prometheusVecClient{

		//Total Request Counter Vector
		HttpRequestCounter: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: cfg.Prefix,
			Subsystem: cfg.Subsystem,
			Name:      extHttpRequestsCount,
			Help:      "Number of External HTTP operations",
		}, []string{"code", "url", "method"}),

		//Request History
		httpRequestHistogram: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: cfg.Prefix,
			Subsystem: cfg.Subsystem,
			Name:      extHttpRequestsDuration,
			Help:      "The latency of the External HTTP requests.",
			Buckets:   cfg.Buckets,
		}, []string{"code", "url", "method"}),
	}

	m.registerMetrics()

	return m
}

func (m *prometheusVecClient) registerMetrics() {
	prometheus.MustRegister(
		m.httpRequestHistogram,
		m.HttpRequestCounter,
	)
}

// setMetricsConfig Unregister Initiated Metrics, and add new one based on the cfg.
func setMetricsConfig(cfg Config, reg prometheus.Registerer) {
	mc = newPrometheusVecClient(cfg, reg)
}

// UnregisterMetric Will Unregister current metrics, and allow to Init once Again.
func (cm *metricConfig) UnregisterMetric() {
	unregisterMetric()
}
func unregisterMetric() {
	prometheus.Unregister(mc.httpRequestHistogram)
	prometheus.Unregister(mc.HttpRequestCounter)
	metricInitiated = false
}

// InitMetric Init the Metric, Just Do it once from The Main file. For ReInitiation you need to Unregister first.
func (cm *metricConfig) InitMetric(cfg Config, reg prometheus.Registerer) {

	if !metricInitiated {
		unregisterMetric()
		setMetricsConfig(cfg, reg)
		metricInitiated = true
	}
}

// PrometheusMiddleware specifies the metrics that is going to be generated
type prometheusMiddleware struct {
	httpRequestCounter   *prometheus.CounterVec
	httpRequestHistogram *prometheus.HistogramVec

	cfg Config
	reg prometheus.Registerer
}

// NewPrometheusMiddleware creates a new PrometheusMiddleware instance
func NewPrometheusMiddleware(cfg Config, reg prometheus.Registerer) *prometheusMiddleware {

	// If no registerer then set the default one.
	if reg == nil {
		reg = prometheus.DefaultRegisterer
	}

	// Validate the configuration.
	cfg.validate()

	// Create our middleware with all the configuration options.
	m := &prometheusMiddleware{

		//Total Request Counter Vector
		httpRequestCounter: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: cfg.Prefix,
			Subsystem: cfg.Subsystem,
			Name:      httpRequestsCount,
			Help:      "Number of HTTP operations",
		}, []string{"handler", "method", "code", "platform"}),

		//Request History
		httpRequestHistogram: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: cfg.Prefix,
			Subsystem: cfg.Subsystem,
			Name:      httpRequestsDuration,
			Help:      "The latency of the HTTP requests.",
			Buckets:   cfg.Buckets,
		}, []string{"handler", "method", "code", "platform"}),

		cfg: cfg,
		reg: reg,
	}

	// Register all the middleware metrics on prometheus registerer.
	m.registerMetrics()

	return m
}

func (m *prometheusMiddleware) registerMetrics() {
	m.reg.MustRegister(
		m.httpRequestHistogram,
		m.httpRequestCounter,
	)
}

// responseWriter wraps http.ResponseWriter in order to capture HTTP status and response length information.
type responseWriter struct {
	http.ResponseWriter
	Status       int
	BytesWritten int64
}

func (r *responseWriter) Write(p []byte) (int, error) {
	written, err := r.ResponseWriter.Write(p)
	r.BytesWritten += int64(written)
	return written, err
}

// WriteHeader records the response status and then writes HTTP headers.
func (r *responseWriter) WriteHeader(status int) {
	r.Status = status
	r.ResponseWriter.WriteHeader(status)
}

func sanitizeMethod(m string) string {
	return strings.ToUpper(m)
}

func sanitizeCode(s int) string {
	return strconv.Itoa(s)
}

// Generic url aggregator ie. /digits will be replaced with /*
func aggregatePath(url *url.URL, excludeUrls []string) string {
	//skipp excludeUrls
	for _, eUrl := range excludeUrls {
		if strings.Contains(url.Path, eUrl) {
			return url.Host + url.Path
		}
	}

	//aggregate urls
	digits := regexp.MustCompile(`/(\d+)`)

	return url.Host + digits.ReplaceAllString(url.Path, "/*")
}

func (c *metricClient) getMetricsURL(req *retryablehttp.Request) string {
	metricsURL := req.URL.Host + req.URL.Path
	if c.Config == nil {
		return metricsURL
	}

	if c.Config.MiddleWareSetting.CustomMetricsURL != "" {
		metricsURL = c.Config.MiddleWareSetting.CustomMetricsURL
	} else {
		if req.Method == "GET" && c.Config.MiddleWareSetting.AggregateGetMethodPath ||
			req.Method == "HEAD" && c.Config.MiddleWareSetting.AggregateHeadMethodPath ||
			req.Method == "DELETE" && c.Config.MiddleWareSetting.AggregateDeleteMethodPath ||
			req.Method == "PUT" && c.Config.MiddleWareSetting.AggregatePutMethodPath {
			if c.Config.MiddleWareSetting.AggregatePathFunc != nil {
				metricsURL = c.Config.MiddleWareSetting.AggregatePathFunc(req.URL, c.Config.MiddleWareSetting.AggregateExcludeUrls)
			} else {
				metricsURL = aggregatePath(req.URL, c.Config.MiddleWareSetting.AggregateExcludeUrls)
			}
		}

		if req.Method == "POST" && c.Config.MiddleWareSetting.AggregatePostMethodPath {
			metricsURL = aggregatePath(req.URL, c.Config.MiddleWareSetting.AggregateExcludeUrls)
		}
	}

	return metricsURL
}

// Config is the configuration for the middleware and Client.
type Config struct {
	// Prefix is the prefix that will be set on the metrics, by default it will be empty.
	Prefix string
	// Namespace, Subsystem, and Name are components of the fully-qualified
	Subsystem string
	// Buckets are the buckets used by Prometheus for the HTTP request metrics, by default
	// Uses Prometheus default buckets (from 5ms to 10s).
	Buckets []float64
	// GroupedStatus will group the status label in the form of `\dxx`, for example,
	// 200, 201, and 203 will have the label `code="2xx"`. This impacts on the cardinality
	// of the metrics and also improves the performance of queries that are grouped by
	// status code because there are already aggregated in the metric.
	// By default will be false.
	GroupedStatus     bool
	MiddleWareSetting MiddleWareSetting
}

// validate Validate the bucket
func (c *Config) validate() {
	if len(c.Buckets) == 0 {
		c.Buckets = prometheus.DefBuckets
	}
}
