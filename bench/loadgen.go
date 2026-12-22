// loadgen is a small keep-alive HTTP load generator for the pkg:web
// benchmarks. It uses Go's standard HTTP client with connection pooling so
// the client is not the bottleneck.
//
//   go run loadgen.go -url http://127.0.0.1:18080 -path / -c 32 -d 5
package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type result struct {
	ok      int64
	errs    int64
	latency []time.Duration
	errMsg  string
}

func main() {
	base := flag.String("url", "http://127.0.0.1:18080", "base URL")
	path := flag.String("path", "/", "request path")
	method := flag.String("method", "GET", "HTTP method")
	body := flag.String("body", "", "request body")
	conc := flag.Int("c", 32, "concurrent workers")
	dur := flag.Duration("d", 5*time.Second, "measurement duration")
	warm := flag.Duration("w", 1*time.Second, "warmup duration")
	flag.Parse()

	tr := &http.Transport{
		MaxIdleConns:        *conc * 4,
		MaxIdleConnsPerHost: *conc * 4,
		DisableCompression:  true,
		ForceAttemptHTTP2:   false,
	}
	client := &http.Client{Transport: tr, Timeout: 10 * time.Second}
	target := strings.TrimRight(*base, "/") + *path

	run := func(d time.Duration) (int64, int64, []time.Duration) {
		deadline := time.Now().Add(d)
		var wg sync.WaitGroup
		results := make([]result, *conc)
		for i := 0; i < *conc; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				r := &results[idx]
				for time.Now().Before(deadline) {
					var rd io.Reader
					if *method == "POST" {
						rd = strings.NewReader(*body)
					}
					req, err := http.NewRequest(*method, target, rd)
					if err != nil {
						r.errs++
						if r.errMsg == "" {
							r.errMsg = err.Error()
						}
						continue
					}
					if *method == "POST" {
						req.Header.Set("Content-Type", "text/plain")
					}
					t0 := time.Now()
					resp, err := client.Do(req)
					if err != nil {
						r.errs++
						if r.errMsg == "" {
							r.errMsg = err.Error()
						}
						continue
					}
					io.Copy(io.Discard, resp.Body)
					resp.Body.Close()
					dt := time.Since(t0)
					if resp.StatusCode != 200 {
						r.errs++
						continue
					}
					r.ok++
					r.latency = append(r.latency, dt)
				}
			}(i)
		}
		wg.Wait()
		var ok, errs int64
		var lat []time.Duration
		sampleErr := ""
		for _, r := range results {
			ok += r.ok
			errs += r.errs
			lat = append(lat, r.latency...)
			if sampleErr == "" && r.errMsg != "" {
				sampleErr = r.errMsg
			}
		}
		if sampleErr != "" {
			fmt.Fprintf(os.Stderr, "sample error: %s\n", sampleErr)
		}
		return ok, errs, lat
	}

	run(*warm)
	start := time.Now()
	ok, errs, lat := run(*dur)
	elapsed := time.Since(start).Seconds()
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	pct := func(p float64) time.Duration {
		if len(lat) == 0 {
			return 0
		}
		idx := int(float64(len(lat)-1) * p)
		return lat[idx]
	}
	fmt.Printf("requests=%d errors=%d elapsed=%.2fs rps=%.0f p50=%.2fms p90=%.2fms p99=%.2fms\n",
		ok, errs, elapsed, float64(ok)/elapsed,
		float64(pct(0.50).Microseconds())/1000.0,
		float64(pct(0.90).Microseconds())/1000.0,
		float64(pct(0.99).Microseconds())/1000.0)
	if errs > 0 {
		os.Exit(1)
	}
}
