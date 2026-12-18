package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"mall/pkg/metrics"
)

func TestMetricsObservesRecoveredPanicAndDecrementsGauge(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := metrics.New(true)
	engine := gin.New()
	// Metrics must wrap Recovery so it observes the final 500 after recovery.
	engine.Use(Metrics(m), Recovery())
	engine.GET("/panic", func(*gin.Context) { panic("test panic") })

	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("panic response status = %d, want 500", recorder.Code)
	}

	metricsRecorder := httptest.NewRecorder()
	m.Handler().ServeHTTP(metricsRecorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	metricsResponse := metricsRecorder.Result()
	defer metricsResponse.Body.Close()
	body, err := io.ReadAll(metricsResponse.Body)
	if err != nil {
		t.Fatalf("read metrics response: %v", err)
	}
	text := string(body)
	requestRecorded := false
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "mall_http_requests_total{") &&
			strings.Contains(line, `route="/panic"`) &&
			strings.Contains(line, `status="500"`) &&
			strings.HasSuffix(line, " 1") {
			requestRecorded = true
			break
		}
	}
	if !requestRecorded {
		t.Fatalf("panic request was not recorded as 500:\n%s", text)
	}
	if !strings.Contains(text, "mall_http_in_flight_requests 0") {
		t.Fatalf("in-flight gauge did not return to zero:\n%s", text)
	}
}
