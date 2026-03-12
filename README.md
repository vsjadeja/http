# README #

### What is this repository for? ###

* http package go-retryablehttp with Prometheus metric for internal and external calls.
* Version 0.1

### How do I get set up? ###
* Initials Metric server through http package or manually.  
```go
//From Package:

import zhhtp "github.com/vsjadeja/http"

mhttp := zhhtp.NewMetricClient()
mhttp.MetricConfig.InitMuxMetricServer(Version, strconv.Itoa(MetricServerPort))

//Manually: 
srv.httpMux.Handle(MetricsPath, promhttp.Handler())

```
* Set up middleware that wraps the http.handler for internal calls at the moment support:
**GorillaMux
**Ozoo Routing 
```go
//From Package:

import zhhtp "github.com/vsjadeja/http"

promotheusMiddleware := zhttp.NewPrometheusMiddleware(
		zhttp.Config{
			Prefix:        zmmetric.Namespace,
			Buckets:       zmmetric.TimeBucketsMedium,
			GroupedStatus: false,
		},
		nil)
		
//Based on your router add the handler 
//For GorillaMux
r.Use(promotheusMiddleware.HandlerGorillaMux, )
//For Ozzo
r.Use(promotheusMiddleware.HandlerOzzo,)

```
* Using The Client from the package that record metric(Counter, Histogram) for each external calls, and the histogram will be calculated based on the start
  time till the response body is available.
```go
import zhhtp "github.com/vsjadeja/http"
//Prepare the Request
req, err := zhhtp.NewRequest("POST", URL, bytes.NewBuffer(jsonValue))
//Prepare the Client
mClient := zhhtp.NewMetricClient()

//Http Call
/// wraps calling an HTTP method with default policies, and add the metrics for it.
rData, err := mClient.DoRequest(req)

/// wraps calling an HTTP method with Retry policy, retry based on the r and duration based on t, and add the metrics for it.
rData, err := mClient.DoRequestWithRetry(req,r int, t time.Duration)

//The rData is 
type ResponseDataType struct {
Body []byte
St   status
}
//Code: resp.StatusCode,
//Text: http.StatusText(resp.StatusCode),
type status struct {
Code int
Text string
}
```

* Setup Telemetry .  
```go
//From Package:

import zhhtp "github.com/vsjadeja/http"

mhttp := zhhtp.NewMetricClient()
mhttp.MetricConfig.InitMuxMetricServer(Version, strconv.Itoa(MetricServerPort))

//Manually: 
srv.httpMux.Handle(MetricsPath, promhttp.Handler())

```
* Set up middleware that wraps the http.handler for internal calls at the moment support:
**GorillaMux
**Ozoo Routing 
```go
//From Package:

import zhhtp "github.com/vsjadeja/http"

a := zmhttp.NewTelemetry(`localhost`, `6831`, `service-a`)

//initialize telemetry
if err :=  a.InitializeTelemetry(); err != nil {
	....
}
		
//Based on your router add the handler 
//For GorillaMux
r := mux.NewRouter()

r.Use(
	a.TelemetryMiddleware(),
)
//For HTTP middleware
mux := http.NewServeMux()

finalHandler := http.HandlerFunc(xyz)
mux.Handle("/", a.TelemetryHttpMiddleWare((middlewareTwo(finalHandler))))

//Ozoo Router
router := routing.New()

// using http.HandlerFunc
router.Use(a.TelemetryOzooMiddleWare(),)

```
### Contribution guidelines ###

* Writing tests
* Code review

### Who do I talk to? ###

* Repo owner or admin