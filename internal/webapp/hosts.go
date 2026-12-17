package webapp

import (
	"net"
	"net/http"
	"strings"

	"go.laravel.com/web"
)

// localHostsOnly refuses a request for a domain name other than localhost.
// While Mailnook listens on loopback only, that is a web page that pointed
// its own domain at 127.0.0.1 to read the inbox (DNS rebinding).
func localHostsOnly(r *web.Request, next web.Next) *web.Response {
	host := r.Hostname()
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || net.ParseIP(host) != nil {
		return next(r)
	}

	return web.Abortf(http.StatusMisdirectedRequest, "Mailnook only answers to localhost and IP addresses, not %q.", host)
}

// loopback reports whether host only accepts connections from this machine.
func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)

	return ip != nil && ip.IsLoopback()
}
