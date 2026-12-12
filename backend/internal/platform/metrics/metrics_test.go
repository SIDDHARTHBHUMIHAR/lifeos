package metrics

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/hibiken/asynq"
)

func TestHTTPAndJobMetrics(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(HTTP())
	r.GET("/api/v1/tasks/:id", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	for _, id := range []string{"a", "b", "c"} {
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/v1/tasks/"+id, nil))
	}
	h := Jobs(asynq.HandlerFunc(func(context.Context, *asynq.Task) error { return errors.New("boom") }))
	_ = h.ProcessTask(context.Background(), asynq.NewTask("test:job", nil))

	// Serve on a free port and scrape it.
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	l.Close()
	stop := Serve(addr, slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer stop(context.Background())
	var body string
	for i := 0; i < 50; i++ {
		if res, err := http.Get("http://" + addr + "/metrics"); err == nil {
			b, _ := io.ReadAll(res.Body)
			res.Body.Close()
			body = string(b)
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, want := range []string{
		`lifeos_http_requests_total{method="GET",route="/api/v1/tasks/:id",status="204"} 3`,
		`lifeos_jobs_total{result="error",type="test:job"} 1`,
		"go_goroutines",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics lack %q", want)
		}
	}
	if strings.Contains(body, "/api/v1/tasks/a") {
		t.Error("raw paths leak into labels")
	}
}
