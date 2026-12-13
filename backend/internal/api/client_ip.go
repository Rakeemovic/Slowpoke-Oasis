package api

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/Rakeemovic/slowpoke-oasis/backend/internal/auth"
)

// withClient returns the request context with the client address, for the
// per-client rate limits (rule A11).
func (s *Server) withClient(r *http.Request) context.Context {
	return auth.WithClient(r.Context(), s.clientIP(r))
}

// clientIP is the address in the configured header or, without one, the
// address of the connection. In a list such as X-Forwarded-For the last
// entry counts: the proxy next to the server appends it, while earlier
// entries come from the client and can be anything.
func (s *Server) clientIP(r *http.Request) netip.Addr {
	if s.clientIPHeader != "" {
		if v := r.Header.Values(s.clientIPHeader); len(v) > 0 {
			entries := strings.Split(v[len(v)-1], ",")
			if addr, err := netip.ParseAddr(strings.TrimSpace(entries[len(entries)-1])); err == nil {
				return addr
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, _ := netip.ParseAddr(host)
	return addr
}
