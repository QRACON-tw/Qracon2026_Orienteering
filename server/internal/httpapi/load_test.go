package httpapi

import (
	"net/http"
	"net/http/httptest"
	"sort"
	"sync"
	"testing"
	"time"
)

func TestConcurrentLiveness(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	s := httptest.NewServer(NewRouter(RouterOptions{}))
	defer s.Close()
	const workers, rounds = 32, 100
	client := s.Client()
	client.Timeout = 5 * time.Second
	samples := make([]time.Duration, workers*rounds)
	var wg sync.WaitGroup
	start := time.Now()
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for j := 0; j < rounds; j++ {
				before := time.Now()
				resp, err := client.Get(s.URL + "/health/live")
				if err != nil {
					t.Error(err)
					return
				}
				resp.Body.Close()
				if resp.StatusCode != http.StatusNoContent {
					t.Errorf("status %d", resp.StatusCode)
					return
				}
				samples[worker*rounds+j] = time.Since(before)
			}
		}(i)
	}
	wg.Wait()
	elapsed := time.Since(start)
	if t.Failed() {
		return
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	t.Logf("%.0f requests/s p95=%s p99=%s", float64(len(samples))/elapsed.Seconds(), samples[len(samples)*95/100-1], samples[len(samples)*99/100-1])
}
