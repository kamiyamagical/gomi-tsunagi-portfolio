package httpapi

import (
	"net"
	"net/http"
	"net/url"
)

// DevAccount is configured only by the local development launcher. Passwords
// remain server-side and go through the normal login/session checks.
type DevAccount struct {
	LoginName string `json:"login_name"`
	Label     string `json:"label"`
	Password  string `json:"-"`
}

func loopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func localDevelopmentRequest(r *http.Request) bool {
	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !loopbackHost(remote) {
		return false
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if !loopbackHost(host) {
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || !loopbackHost(u.Hostname()) {
			return false
		}
	}
	return true
}
