package syncer

import (
	"net"
	"net/url"
	"strings"
)

func urlParse(raw string) (*url.URL, error) {
	return url.Parse(raw)
}

func isLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback()
	}
	return false
}
