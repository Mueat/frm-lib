package http

import (
	"net"
	stdhttp "net/http"
	"strings"
)

// clientIP 解析客户端 IP。仅当直连对端属于 TrustedProxies 时，才解析 X-Forwarded-For / X-Real-IP。
// TrustedProxies 支持单个 IP 或 CIDR（如 10.0.0.0/8）；空表示不信任任何代理头。
func clientIP(req *stdhttp.Request, trusted []string) string {
	if req == nil {
		return ""
	}
	remote := req.RemoteAddr
	if host, _, err := net.SplitHostPort(remote); err == nil {
		remote = host
	}
	remoteIP := net.ParseIP(strings.TrimSpace(remote))
	if remoteIP == nil {
		return remote
	}
	if !ipInAny(remoteIP, trusted) {
		return remote
	}

	// X-Forwarded-For: client, proxy1, proxy2；从右向左找到第一个不可信地址。
	if xff := req.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		var leftmost string
		for i := len(parts) - 1; i >= 0; i-- {
			candidate := strings.TrimSpace(parts[i])
			ip := net.ParseIP(candidate)
			if ip == nil {
				continue
			}
			leftmost = candidate
			if !ipInAny(ip, trusted) {
				return candidate
			}
		}
		if leftmost != "" {
			return leftmost
		}
	}
	if realIP := strings.TrimSpace(req.Header.Get("X-Real-IP")); realIP != "" && net.ParseIP(realIP) != nil {
		return realIP
	}
	return remote
}

func ipInAny(ip net.IP, trusted []string) bool {
	for _, entry := range trusted {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			if _, network, err := net.ParseCIDR(entry); err == nil && network.Contains(ip) {
				return true
			}
			continue
		}
		if trustedIP := net.ParseIP(entry); trustedIP != nil && trustedIP.Equal(ip) {
			return true
		}
	}
	return false
}

func trustedProxies() []string {
	conf := currentConfig()
	if len(conf.TrustedProxies) == 0 {
		return nil
	}
	rst := make([]string, len(conf.TrustedProxies))
	copy(rst, conf.TrustedProxies)
	return rst
}
