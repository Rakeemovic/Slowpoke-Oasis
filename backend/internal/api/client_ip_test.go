package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// registerFrom sends a registration with the given connection address and
// headers and returns the status.
func registerFrom(h http.Handler, name, remoteAddr string, header http.Header) int {
	req := httptest.NewRequest(http.MethodPost, "/auth/register",
		strings.NewReader(`{"username":"`+name+`","password":"`+testPassword+`"}`))
	req.RemoteAddr = remoteAddr
	for k, v := range header {
		req.Header[k] = v
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestRegistrationsAreLimitedPerConnectionAddress(t *testing.T) {
	h := newTestHandler(t)
	for i, name := range []string{"bob", "carol", "dave"} {
		if code := registerFrom(h, name, "203.0.113.7:4000", nil); code != http.StatusCreated {
			t.Fatalf("registration %d: status %d", i+1, code)
		}
	}
	if code := registerFrom(h, "erin", "203.0.113.7:4001", nil); code != http.StatusTooManyRequests {
		t.Fatalf("fourth: status %d, want 429", code)
	}
	// Without CLIENT_IP_HEADER the header is ignored, so it cannot be forged.
	forged := http.Header{"X-Forwarded-For": {"198.51.100.1"}}
	if code := registerFrom(h, "erin", "203.0.113.7:4001", forged); code != http.StatusTooManyRequests {
		t.Fatalf("forged header: status %d, want 429", code)
	}
}

func TestClientIPHeaderUsesItsLastEntry(t *testing.T) {
	s := newTestServer(t)
	s.TrustClientIPHeader("X-Forwarded-For")
	h := s.Routes()
	const proxy = "172.18.0.1:5000"
	// The client controls the first entries; the proxy appends the real one.
	for i, name := range []string{"bob", "carol", "dave"} {
		header := http.Header{"X-Forwarded-For": {fmt.Sprintf("10.0.0.%d, 203.0.113.7", i)}}
		if code := registerFrom(h, name, proxy, header); code != http.StatusCreated {
			t.Fatalf("registration %d: status %d", i+1, code)
		}
	}
	if code := registerFrom(h, "erin", proxy, http.Header{"X-Forwarded-For": {"203.0.113.7"}}); code != http.StatusTooManyRequests {
		t.Fatalf("same client: status %d, want 429", code)
	}
	if code := registerFrom(h, "erin", proxy, http.Header{"X-Forwarded-For": {"203.0.113.8"}}); code != http.StatusCreated {
		t.Fatalf("other client: status %d, want 201", code)
	}
}
