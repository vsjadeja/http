package http

import (
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/urfave/negroni"

	routing "github.com/go-ozzo/ozzo-routing/v2"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

//InitMuxMetricServer Init "/metrics" on the existing Server
func (cm *metricConfig) InitMuxMetricServer(Version string, metricPort string) {
	wg := &sync.WaitGroup{}
	metricPort = fmt.Sprintf(":%v", metricPort)
	go func() {

		metricMuxServer := http.NewServeMux()
		metricMuxServer.Handle("/metrics", promhttp.Handler())

		ms := &http.Server{
			Addr:              metricPort,
			Handler:           metricMuxServer,
			TLSConfig:         nil,
			ReadTimeout:       time.Second * 20,
			ReadHeaderTimeout: 0,
			WriteTimeout:      time.Second * 20,
			IdleTimeout:       time.Second * 60,
			MaxHeaderBytes:    0,
			TLSNextProto:      nil,
			ConnState:         nil,
			ErrorLog:          nil,
			BaseContext:       nil,
			ConnContext:       nil,
		}

		//go server.GracefulShutdown(ms, 10*time.Second, logger.Infof)
		wg.Add(1)
		if err := ms.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("Metric Server %v is Not running at %v", Version, metricPort)
		}
		wg.Done()
	}()
	log.Printf("Metric Server %v is running at %v", Version, metricPort)

}

type metricConfig struct {
}

//HandlerOzzo is a middleware that wraps the Ozoo routing.Handler and it record
//how long the handler took to run, which path was called, and the status code.
// his method is going to be used with Ozoo Routing.
//How to use
//Create our middleware factory with the zoodmall metric package settings.
//	promotheusMiddleware := zmhttp.NewPrometheusMiddleware(
//		zmhttp.Config{
//			Prefix:        zmmetric.Namespace,
//			Buckets:       zmmetric.TimeBucketsMedium,
//			GroupedStatus: false,
//		},
//		nil)
//router.Use(
//promotheusMiddleware.Handler(), //Dont change position

func (m *prometheusMiddleware) HandlerOzzo() routing.Handler {
	return func(c *routing.Context) error {
		begin := time.Now()

		rw := &responseWriter{ResponseWriter: c.Response, Status: http.StatusOK}
		c.Response = rw

		err := c.Next()

		method := sanitizeMethod(c.Request.Method)

		path := c.Request.URL.Path

		if rw.Status != http.StatusNotFound {
			if m.cfg.MiddleWareSetting.AggregatePathFunc != nil {
				path = m.cfg.MiddleWareSetting.AggregatePathFunc(c.Request.URL, m.cfg.MiddleWareSetting.AggregateExcludeUrls)
			} else {
				path = aggregatePath(c.Request.URL, m.cfg.MiddleWareSetting.AggregateExcludeUrls)
			}
		}

		//404 Not found aggregate
		if rw.Status == http.StatusNotFound {
			path = "/not_found"
		}

		code := sanitizeCode(rw.Status)

		defer func() {

			duration := time.Since(begin).Seconds()

			//Total Request Counter
			m.httpRequestCounter.WithLabelValues(path, method, code, getPlatform(c.Request)).Inc()

			//Request History with duration
			m.httpRequestHistogram.WithLabelValues(path, method, code, getPlatform(c.Request)).Observe(duration)
		}()
		return err
	}
}

//HandlerGorillaMux is a middleware that wraps the http.handler and it record
//// how long the handler took to run, which path was called, and the status code.
//// This method is going to be used with GorillaMux Routing.
////How to Use: in your router
////promotheusMiddleware := metrics.NewPrometheusMiddleware(
//		metrics.Config{
//			Prefix:        "zm",
//			Buckets:     []float64{0.001, 0.005, 0.015, 0.05, 0.1, 0.25, 0.5, 0.75, 1, 1.5, 2, 3.5, 5},
//			GroupedStatus: false,
//		},
//		nil)
//	r := mux.NewRouter().StrictSlash(true)
//	r.Use(promotheusMiddleware.HandlerGorillaMux,)

func (m *prometheusMiddleware) HandlerGorillaMux(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		begin := time.Now()
		rw := &responseWriter{
			Status:         http.StatusOK,
			ResponseWriter: w,
		}
		next.ServeHTTP(rw, r)

		method := sanitizeMethod(r.Method)

		path := r.URL.Path

		if rw.Status != http.StatusNotFound {
			if m.cfg.MiddleWareSetting.AggregatePathFunc != nil {
				path = m.cfg.MiddleWareSetting.AggregatePathFunc(r.URL, m.cfg.MiddleWareSetting.AggregateExcludeUrls)
			} else {
				path = aggregatePath(r.URL, m.cfg.MiddleWareSetting.AggregateExcludeUrls)
			}
		}

		//404 Not found aggregate
		if m.cfg.MiddleWareSetting.AggregateStatusCode404Path && rw.Status == http.StatusNotFound {
			path = "/not_found"
		}
		code := sanitizeCode(rw.Status)
		defer func() {

			duration := time.Since(begin).Seconds()

			//Total Request Counter
			m.httpRequestCounter.WithLabelValues(path, method, code, getPlatform(r)).Inc()

			//Request History with duration
			m.httpRequestHistogram.WithLabelValues(path, method, code, getPlatform(r)).Observe(duration)
		}()
	})
}

//HttpMiddleWare is a middleware that wraps the http.handler and record it via prometheus .
func (m *prometheusMiddleware) HttpMiddleWare(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		span := trace.SpanFromContext(r.Context())

		begin := time.Now()
		// add negroni logging response writer there
		nw := negroni.NewResponseWriter(w)

		next.ServeHTTP(nw, r)

		httpCode := nw.Status()

		span.SetAttributes(attribute.Int(`http.code`, httpCode))

		method := sanitizeMethod(r.Method)

		path := r.URL.Path

		if m.cfg.MiddleWareSetting.AggregateStatusCode404Path && httpCode == http.StatusNotFound {
			path = "/not_found"
		}

		if httpCode != http.StatusNotFound {
			if m.cfg.MiddleWareSetting.AggregatePathFunc != nil {
				path = m.cfg.MiddleWareSetting.AggregatePathFunc(r.URL, m.cfg.MiddleWareSetting.AggregateExcludeUrls)
			} else {
				path = aggregatePath(r.URL, m.cfg.MiddleWareSetting.AggregateExcludeUrls)
			}
		}

		code := sanitizeCode(httpCode)
		defer func() {

			duration := time.Since(begin).Seconds()

			//Total Request Counter
			m.httpRequestCounter.WithLabelValues(path, method, code, getPlatform(r)).Inc()
			//Request History with duration
			m.httpRequestHistogram.WithLabelValues(path, method, code, getPlatform(r)).Observe(duration)
		}()
	})
}

//telemetry handler for Gorila Mux
func (m *prometheusMiddleware) TelemetryHandlerGorillaMux(trace trace.Tracer) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

			rw := &responseWriter{
				Status:         http.StatusOK,
				ResponseWriter: w,
			}

			path := r.URL.Path

			//404 Not found aggregate
			if m.cfg.MiddleWareSetting.AggregateStatusCode404Path && rw.Status == http.StatusNotFound {
				path = "/not_found"
			}

			if rw.Status != http.StatusNotFound {
				if m.cfg.MiddleWareSetting.AggregatePathFunc != nil {
					path = m.cfg.MiddleWareSetting.AggregatePathFunc(r.URL, m.cfg.MiddleWareSetting.AggregateExcludeUrls)
				} else {
					path = aggregatePath(r.URL, m.cfg.MiddleWareSetting.AggregateExcludeUrls)
				}
			}

			ctx, span := trace.Start(r.Context(), path)
			defer span.End()

			ip := r.RemoteAddr
			xReal := r.Header.Get("X-Real-IP")
			if xReal != "" {
				ip = xReal
			}

			span.SetAttributes(
				attribute.String("client.remote_addr", ip),
				attribute.String("client.method", r.Method),
			)
			next.ServeHTTP(rw, r.WithContext(ctx))
		})
	}
}

// MiddlewareChain adding more than one layer of middleware
// by specifying them as a list. It will run the last specified handler first.
//******Experimental  Please do not use in production********
func (m *prometheusMiddleware) MiddlewareChain(h http.Handler, middleware ...func(http.Handler) http.Handler) http.Handler {
	for _, mw := range middleware {
		h = mw(h)
	}
	return h
}
