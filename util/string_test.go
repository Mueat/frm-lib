package util

import (
	"strings"
	"testing"
)

func TestStringFixes(t *testing.T) {
	if got := Nl2br("a\n", true); got != "a<br />" {
		t.Fatalf("Nl2br trailing newline = %q", got)
	}
	if got := Nl2br("a\r\nb\nc\rd", false); got != "a<br>b<br>c<br>d" {
		t.Fatalf("Nl2br mixed = %q", got)
	}
	if got := Strstr("hello world", "world"); got != "world" {
		t.Fatalf("Strstr = %q", got)
	}
	if got := Strstr("baab", "ab"); got != "ab" {
		t.Fatalf("Strstr baab = %q", got)
	}
	if got := Stripos("Hello World", "world", -5); got != 6 {
		t.Fatalf("Stripos negative offset = %d", got)
	}
	if got := Stripos("Hello", "x", -1); got != -1 {
		t.Fatalf("Stripos missing = %d", got)
	}
	if got := Substr("abc", 5, 2); got != "" {
		t.Fatalf("Substr out of range = %q", got)
	}
	if got := Substr("abcdef", 1, -2); got != "bcd" {
		t.Fatalf("Substr negative length = %q", got)
	}
	if got := Substr("abc", 1, -1); got != "bc" {
		t.Fatalf("Substr length -1 = %q", got)
	}

	m := map[string]interface{}{}
	if err := ParseStr("%20=x&a=1", m); err != nil {
		t.Fatalf("ParseStr error: %v", err)
	}
	if m["a"] != "1" {
		t.Fatalf("ParseStr m = %v", m)
	}

	if got, err := Rawurldecode("a+b%20c"); err != nil || got != "a+b c" {
		t.Fatalf("Rawurldecode = %q, %v", got, err)
	}
	if got := Rawurlencode("a b+c"); got != "a%20b%2Bc" {
		t.Fatalf("Rawurlencode = %q", got)
	}
}

func TestValidationFixes(t *testing.T) {
	mobileTrue := []string{"13800138000", "19912345678"}
	for _, s := range mobileTrue {
		if !IsMobile(s) {
			t.Fatalf("IsMobile(%q) = false", s)
		}
	}
	mobileFalse := []string{"1|12345678", "1301234", "1380013800a", "12800138000", "138001380001"}
	for _, s := range mobileFalse {
		if IsMobile(s) {
			t.Fatalf("IsMobile(%q) = true", s)
		}
	}
	if !IsEmail("Test@Example.COM") {
		t.Fatalf("uppercase email should be valid")
	}
	if IsEmail("not-an-email") {
		t.Fatalf("invalid email accepted")
	}
	if !IsURL("https://example.com/path") {
		t.Fatalf("valid URL rejected")
	}
	if IsQQ("01234") || !IsQQ("12345") {
		t.Fatalf("IsQQ boundary failed")
	}

	if !IsIPV4("192.168.1.1") {
		t.Fatalf("valid ipv4 rejected")
	}
	for _, s := range []string{"1.2.3.4abc", "::1", "999.1.1.1", "1.2.3"} {
		if IsIPV4(s) {
			t.Fatalf("IsIPV4(%q) = true", s)
		}
	}
	if !IsIP("::1") || !IsIP("1.2.3.4") || IsIP("nope") {
		t.Fatalf("IsIP results unexpected")
	}
}

func TestMiscFixes(t *testing.T) {
	// VersionCompare 不应因空段越界 panic。
	_ = VersionCompare("1.", "1.0", "<")
	_ = VersionCompare("1..2", "1.0", ">")
	if !VersionCompare("1.2", "1.10", "<") {
		t.Fatalf("version compare numeric order failed")
	}

	v, err := Unpack(nil, "abc")
	if err != nil {
		t.Fatalf("Unpack error: %v", err)
	}
	if b, ok := v.([]byte); !ok || string(b) != "abc" {
		t.Fatalf("Unpack = %#v", v)
	}

	if got := Round(-1.5); got != -2 {
		t.Fatalf("Round(-1.5) = %v", got)
	}
	if got := Round(2.5); got != 3 {
		t.Fatalf("Round(2.5) = %v", got)
	}
	if got := Rand(1, 1); got != 1 {
		t.Fatalf("Rand(1,1) = %d", got)
	}

	if IsNumeric("   ") {
		t.Fatalf("IsNumeric(spaces) should be false")
	}
	if !IsNumeric(" 123 ") || !IsNumeric("-1.5e2") {
		t.Fatalf("IsNumeric valid numeric rejected")
	}

	key := "FRMLIB_TEST_PUTENV"
	if err := Putenv(key + "=a=b"); err != nil {
		t.Fatalf("Putenv error: %v", err)
	}
	if got := Getenv(key); got != "a=b" {
		t.Fatalf("Putenv value = %q", got)
	}
	if err := Putenv("noequals"); err == nil {
		t.Fatalf("Putenv without '=' should return error")
	}

	orig := []interface{}{1, 2, 3}
	rev := ArrayReverse(orig)
	if orig[0] != 1 || rev[0] != 3 {
		t.Fatalf("ArrayReverse must not mutate input: orig=%v rev=%v", orig, rev)
	}
	if InArray(1, nil) {
		t.Fatalf("InArray nil should be false")
	}
	if InArray(2, []int{1, 2}) != true {
		t.Fatalf("InArray slice failed")
	}

	if got := IP2long("::1"); got != 0 {
		t.Fatalf("IP2long IPv6 = %d", got)
	}
	if got := IP2long("127.0.0.1"); got != 2130706433 {
		t.Fatalf("IP2long IPv4 = %d", got)
	}
	if Long2ip(2130706433) != "127.0.0.1" {
		t.Fatalf("Long2ip failed")
	}
	_ = GetServerIP()
	if GetGID() == 0 {
		t.Fatalf("GetGID returned 0")
	}
	_ = strings.TrimSpace("")
}
