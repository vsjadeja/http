package http

import (
	"net"
	"net/http"
	"runtime"
	"time"
)

// An Option configures a Server.
type Option interface {
	apply(*metricClient)
}

// optionFunc wraps a function, so it satisfies the Option interface.
type optionFunc func(*metricClient)
type LoggerFunc func(format string, a ...interface{}) error

func (f optionFunc) apply(p *metricClient) { f(p) }

func WithRetryNumber(r int) Option {
	return optionFunc(func(c *metricClient) {
		c.httpClient.RetryMax = r
	})
}

func WithRetryDelay(t time.Duration) Option {
	return optionFunc(func(c *metricClient) {
		c.httpClient.RetryWaitMax = t
	})
}

func WithHTTP1() Option {
	return optionFunc(func(c *metricClient) {
		c.httpClient.HTTPClient.Transport = &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   30 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			MaxIdleConns:          100,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
			MaxIdleConnsPerHost:   runtime.GOMAXPROCS(0) + 1,
			ForceAttemptHTTP2:     false,
		}
	})
}

func WithTimeout(t time.Duration) Option {
	return optionFunc(func(c *metricClient) {
		c.httpClient.HTTPClient.Timeout = t
	})
}

func WithRetryMinTime(t time.Duration) Option {
	return optionFunc(func(c *metricClient) {
		c.httpClient.RetryWaitMin = t
	})
}

type httpLogger struct {
	callback LoggerFunc
}

func (h *httpLogger) Printf(s string, args ...interface{}) {
	h.callback(s, args...)
}
func WithLogger(f LoggerFunc) Option {
	return optionFunc(func(c *metricClient) {
		c.httpClient.Logger = &httpLogger{callback: f}
	})
}
