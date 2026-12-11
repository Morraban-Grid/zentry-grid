package server

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

func TestMetrics(t *testing.T) {
	m := NewMetrics()
	h := New(Options{Logger: zerolog.Nop(), Metrics: m})
	get(h, "/healthz")
	get(h, "/random/path")
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("BREW", "/healthz", nil))

	out := get(m.Handler(), "/metrics").Body.String()
	for _, want := range []string{
		`http_requests_total{method="GET",route="/healthz",status="200"} 1`,
		`http_requests_total{method="GET",route="unmatched",status="404"} 1`,
		`method="other"`,
		`http_request_duration_seconds_count{method="GET",route="/healthz"} 1`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("metrics lack %s", want)
		}
	}
	if strings.Contains(out, "/random/path") {
		t.Error("a client path became a label")
	}
}

func TestTLSRequiresVersion13(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	srv.TLS = TLSConfig()
	srv.StartTLS()
	defer srv.Close()

	for version, accepted := range map[uint16]bool{tls.VersionTLS12: false, tls.VersionTLS13: true} {
		transport, ok := srv.Client().Transport.(*http.Transport)
		if !ok {
			t.Fatal("unexpected transport")
		}
		transport = transport.Clone()
		transport.TLSClientConfig.MaxVersion = version
		res, err := (&http.Client{Transport: transport}).Get(srv.URL)
		if err == nil {
			_ = res.Body.Close()
		}
		if (err == nil) != accepted {
			t.Errorf("version %x: error = %v", version, err)
		}
		transport.CloseIdleConnections()
	}
}
