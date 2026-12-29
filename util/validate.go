package util

import (
	"net"
	"regexp"
	"strings"
)

var (
	mobileRegex = regexp.MustCompile(`^1[3-9]\d{9}$`)
	emailRegex  = regexp.MustCompile(`(?i)^[0-9a-z][_.0-9a-z-]{0,31}@([0-9a-z][0-9a-z-]{0,30}[0-9a-z]\.){1,4}[a-z]{2,63}$`)
	urlRegex    = regexp.MustCompile(`^((http|https)://)?(([A-Za-z0-9]+-[A-Za-z0-9]+|[A-Za-z0-9]+)\.)+([A-Za-z]+)[/?]?.*$`)
	qqRegex     = regexp.MustCompile(`^[1-9][0-9]{4,10}$`)
)

// 判断是否是手机号码（中国大陆 11 位手机号）
func IsMobile(mobile string) bool {
	return mobileRegex.MatchString(mobile)
}

// 判断是否是Email
func IsEmail(email string) bool {
	return emailRegex.MatchString(email)
}

// 是否是网址
func IsURL(url string) bool {
	return urlRegex.MatchString(url)
}

// 是否是QQ
func IsQQ(qq string) bool {
	return qqRegex.MatchString(qq)
}

// 是否是IPV4
func IsIPV4(ip string) bool {
	parsed := net.ParseIP(strings.TrimSpace(ip))
	return parsed != nil && parsed.To4() != nil && !strings.Contains(ip, ":")
}

// 是否是IP地址(包含IPV4和IPV6)
func IsIP(ip string) bool {
	address := net.ParseIP(strings.TrimSpace(ip))
	return address != nil
}
