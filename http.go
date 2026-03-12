package http

import (
	"bytes"
	"fmt"
	"io"
	"io/ioutil"
	"net/http"
	"time"

	"github.com/vsjadeja/http/retryablehttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	semconv "go.opentelemetry.io/otel/semconv/v1.10.0"
	"go.opentelemetry.io/otel/trace"
)

type metricClient struct {
	Config       *Config
	MetricConfig metricConfig
	httpClient   *retryablehttp.Client
}

type HTTPClient interface {
	DoRequest(req *retryablehttp.Request) (*http.Response, error)
}

// NewMetricClient Will create new Client with Metric, You need to prepare the request and then DoRequest and Metrics will be added automatically.
func NewMetricClient(opts ...Option) *metricClient {
	c := &metricClient{
		httpClient: retryablehttp.NewClient(),
	}
	c.httpClient.Logger = nil
	c.httpClient.ErrorHandler = func(resp *http.Response, err error, numTries int) (*http.Response, error) {
		return resp, err
	}

	for _, opt := range opts {
		opt.apply(c)
	}

	return c
}

// NewRetryableHttpClient if you would like to use retryablehttp without metric.
func NewRetryableHttpClient(args ...interface{}) *retryablehttp.Client {
	return retryablehttp.NewClient()
}

// NewRequest return the Request for http Client
func NewRequest(method, url string, body io.Reader) (*retryablehttp.Request, error) {
	request, err := retryablehttp.NewRequest(method, url, body)
	if err != nil {
		return nil, err
	}
	return request, nil
}

// Deprecated: DoRequestWithRetry will make the call based on the request and retry based on the r and duration based on t, and add the metrics for it.
func (c *metricClient) DoRequestWithRetry(req *retryablehttp.Request, r int, t time.Duration) (ResponseDataType, error) {
	ctx, span := tracer.Start(req.Context(), "DoRequestWithRetry", trace.WithSpanKind(trace.SpanKindClient))
	defer span.End()

	startTime := time.Now()
	code := "0"

	metricsURL := c.getMetricsURL(req)

	span.SetAttributes(semconv.HTTPClientAttributesFromHTTPRequest(req.Request)...)
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))

	resp, err := c.httpClient.Do(req.WithContext(ctx))

	if err != nil {

		duration := time.Since(startTime).Seconds()

		code = sanitizeCode(http.StatusInternalServerError)
		mc.HttpRequestCounter.WithLabelValues(code, metricsURL, req.Method).Inc()
		mc.httpRequestHistogram.WithLabelValues(code, metricsURL, req.Method).Observe(duration)
		return ResponseDataType{}, err
	}

	// read response body
	bodyBytes, err := ioutil.ReadAll(resp.Body)

	if err != nil {
		duration := time.Since(startTime).Seconds()

		code = sanitizeCode(http.StatusInternalServerError)
		mc.HttpRequestCounter.WithLabelValues(code, metricsURL, req.Method).Inc()
		mc.httpRequestHistogram.WithLabelValues(code, metricsURL, req.Method).Observe(duration)
		return ResponseDataType{}, err
	}

	defer func(Body io.ReadCloser) {
		err := Body.Close()
		if err != nil {
			_ = fmt.Errorf("issue while closing Body: %s", err)
		}

		duration := time.Since(startTime).Seconds()

		code = sanitizeCode(resp.StatusCode)
		mc.HttpRequestCounter.WithLabelValues(code, metricsURL, req.Method).Inc()
		mc.httpRequestHistogram.WithLabelValues(code, metricsURL, req.Method).Observe(duration)

		reqBodyBytes, err := req.BodyBytes()

		if err == nil {
			span.SetAttributes(
				attribute.Int("request.body.size", len(reqBodyBytes)),
			)
		}
		span.SetAttributes(
			attribute.Int("reply.body.size", len(bodyBytes)),
		)

		l := 0
		if len(bodyBytes) > 1000 {
			l = 1000
		} else {
			l = len(bodyBytes) - 1
		}
		if l > 0 {
			span.SetAttributes(
				attribute.String("reply.body", string(bodyBytes)[:l]),
			)
		}

	}(resp.Body)

	span.SetAttributes(
		attribute.Int("reply.status", resp.StatusCode),
	)

	return ResponseDataType{
		Body: bodyBytes,
		St: status{
			Code: resp.StatusCode,
			Text: http.StatusText(resp.StatusCode),
		},
	}, nil
}

// DoRequest will make the call based on the request and add the metrics for it.
func (c *metricClient) DoRequest(req *retryablehttp.Request) (*http.Response, error) {
	ctx, span := tracer.Start(req.Context(), "HTTP: call")
	defer span.End()

	startTime := time.Now()
	code := "0"

	metricsURL := c.getMetricsURL(req)

	span.SetAttributes(semconv.HTTPClientAttributesFromHTTPRequest(req.Request)...)
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(req.Header))

	reqBodyBytes, err := req.BodyBytes()

	if err == nil {
		l := 0
		if len(reqBodyBytes) > 1000 {
			l = 1000
		} else {
			l = len(reqBodyBytes) - 1
		}
		if l > 0 {
			span.SetAttributes(
				attribute.String("request.body", string(reqBodyBytes)[:l]),
			)
		}
	}

	resp, err := c.httpClient.Do(req.WithContext(ctx))
	if err != nil {
		span.SetStatus(codes.Error, "http call failed: "+err.Error())
		duration := time.Since(startTime).Seconds()

		code = sanitizeCode(http.StatusInternalServerError)
		mc.HttpRequestCounter.WithLabelValues(code, metricsURL, req.Method).Inc()
		mc.httpRequestHistogram.WithLabelValues(code, metricsURL, req.Method).Observe(duration)
		return nil, err
	}

	//Read response body
	bodyBytes, err := ioutil.ReadAll(resp.Body)
	if err != nil {

		duration := time.Since(startTime).Seconds()

		code = sanitizeCode(http.StatusInternalServerError)
		mc.HttpRequestCounter.WithLabelValues(code, metricsURL, req.Method).Inc()
		mc.httpRequestHistogram.WithLabelValues(code, metricsURL, req.Method).Observe(duration)
		return nil, err
	}

	buf := append([]byte{}, bodyBytes...)
	rc := io.NopCloser(bytes.NewReader(buf))

	bufResp := append([]byte{}, bodyBytes...)
	rcResp := io.NopCloser(bytes.NewReader(bufResp))

	defer func(Body io.ReadCloser) {
		err := Body.Close()
		if err != nil {
			_ = fmt.Errorf("issue while closing Body: %s", err)
		}

		duration := time.Since(startTime).Seconds()

		code = sanitizeCode(resp.StatusCode)
		mc.HttpRequestCounter.WithLabelValues(code, metricsURL, req.Method).Inc()
		mc.httpRequestHistogram.WithLabelValues(code, metricsURL, req.Method).Observe(duration)

		span.SetAttributes(
			attribute.Int("reply.body.size", len(bodyBytes)),
		)
		l := 0
		if len(bodyBytes) > 1000 {
			l = 1000
		} else {
			l = len(bodyBytes) - 1
		}
		if l > 0 {
			span.SetAttributes(
				attribute.String("reply.body", string(bodyBytes)[:l]),
			)
		}
	}(rc)

	span.SetAttributes(
		attribute.Int("reply.status", resp.StatusCode),
	)

	resp.Body = rcResp

	return resp, nil
}

type status struct {
	Code int
	Text string
}

type ResponseDataType struct {
	Body []byte
	St   status
}
