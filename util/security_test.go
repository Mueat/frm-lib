package util

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAESValidationAndRoundTrip(t *testing.T) {
	key := []byte("0123456789abcdef")
	iv := []byte("abcdef0123456789")
	plain := []byte("hello frm-lib")
	encrypted, err := AesEncrypt(plain, key, iv)
	if err != nil {
		t.Fatalf("AesEncrypt error: %v", err)
	}
	if string(encrypted) == string(plain) {
		t.Fatalf("ciphertext equals plaintext")
	}
	decrypted, err := AesDeCrypt(encrypted, key, iv)
	if err != nil || string(decrypted) != string(plain) {
		t.Fatalf("AesDeCrypt = %q, %v", decrypted, err)
	}
	if _, err := AesEncrypt(plain, key, []byte("short")); err == nil {
		t.Fatalf("invalid iv length should error")
	}
	if _, err := AesDeCrypt(encrypted[:len(encrypted)-1], key, iv); err == nil {
		t.Fatalf("non-block ciphertext should error")
	}
	if _, err := AesDeCrypt(encrypted, key, []byte("short")); err == nil {
		t.Fatalf("invalid iv on decrypt should error")
	}
	tampered := append([]byte(nil), encrypted...)
	tampered[len(tampered)-1] ^= 0xff
	if _, err := AesDeCrypt(tampered, key, iv); err == nil {
		t.Fatalf("tampered padding should error")
	}
	// 空明文也应可往返。
	emptyEnc, err := AesEncrypt(nil, key, iv)
	if err != nil {
		t.Fatalf("AesEncrypt empty: %v", err)
	}
	emptyDec, err := AesDeCrypt(emptyEnc, key, iv)
	if err != nil || len(emptyDec) != 0 {
		t.Fatalf("empty roundtrip = %v, %v", emptyDec, err)
	}
}

func TestJWTFixes(t *testing.T) {
	secret := "test-secret"
	token := GetJWT(JWTReq{Secret: secret, Expire: 60, UID: 1, Aud: JWT_AUD_USER, IP: "1.2.3.4"})
	if strings.Count(token, ".") != 2 {
		t.Fatalf("token format invalid: %q", token)
	}
	tk, err := VerifyJWT(secret, token, JWT_AUD_USER, "1.2.3.4")
	if err != nil || tk.UID != 1 {
		t.Fatalf("VerifyJWT = %+v, %v", tk, err)
	}
	if tk.Jti == "" || !strings.HasPrefix(tk.Jti, "tk") {
		t.Fatalf("unexpected jti: %q", tk.Jti)
	}
	token2 := GetJWT(JWTReq{Secret: secret, Expire: 60, UID: 1, Aud: JWT_AUD_USER, IP: "1.2.3.4"})
	tk2, _ := VerifyJWT(secret, token2, JWT_AUD_USER, "1.2.3.4")
	if tk2 == nil || tk.Jti == tk2.Jti {
		t.Fatalf("jti should be random/unique")
	}
	if _, err := VerifyJWT(secret, token, JWT_AUD_ADMIN, "1.2.3.4"); err == nil {
		t.Fatalf("aud mismatch should fail")
	}
	if _, err := VerifyJWT(secret, token, JWT_AUD_USER, "9.9.9.9"); err == nil {
		t.Fatalf("ip mismatch should fail")
	}
	parts := strings.Split(token, ".")
	parts[1] = Base64URLEncode(`{"uid":999}`)
	if _, err := VerifyJWT(secret, strings.Join(parts, "."), JWT_AUD_USER, "1.2.3.4"); err == nil {
		t.Fatalf("tampered payload should fail signature")
	}

	// header 字段类型异常不应 panic。
	badHeader := Base64URLEncode(`{"alg":123,"typ":"JWT"}`)
	payload := Base64URLEncode(`{"uid":1}`)
	sign := HMAC(sha256.New, badHeader+"."+payload, secret)
	if err := DecryptJWT(badHeader+"."+payload+"."+sign, secret, &JWT{}); err == nil {
		t.Fatalf("non-string alg should return error")
	}
	if err := DecryptJWT("not-a-token", secret, &JWT{}); err == nil {
		t.Fatalf("malformed token should return error")
	}
	if got := GetJWT(JWTReq{Secret: secret, Expire: 60}); got == "" {
		t.Fatalf("GetJWT returned empty")
	}
}

func TestPEMFixes(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	pkcs8PEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8}))
	if _, err := LoadPrivateKey(pkcs8PEM); err != nil {
		t.Fatalf("LoadPrivateKey PKCS8: %v", err)
	}
	pkcs1PEM := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	if _, err := LoadPrivateKey(pkcs1PEM); err != nil {
		t.Fatalf("LoadPrivateKey PKCS1: %v", err)
	}
	pkix, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pkix}))
	if _, err := LoadPublicKey(pubPEM); err != nil {
		t.Fatalf("LoadPublicKey PKIX: %v", err)
	}
	pkcs1PubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&key.PublicKey)}))
	if _, err := LoadPublicKey(pkcs1PubPEM); err != nil {
		t.Fatalf("LoadPublicKey PKCS1: %v", err)
	}

	// 非 RSA 私钥的错误信息不得包含私钥内容。
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ecPKCS8, err := x509.MarshalPKCS8PrivateKey(ecKey)
	if err != nil {
		t.Fatal(err)
	}
	ecPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: ecPKCS8}))
	_, err = LoadPrivateKey(ecPEM)
	if err == nil {
		t.Fatalf("ECDSA private key should be rejected")
	}
	if strings.Contains(err.Error(), "BEGIN PRIVATE KEY") || strings.Contains(err.Error(), ecPEM[len("-----BEGIN PRIVATE KEY-----\n"):len("-----BEGIN PRIVATE KEY-----\n")+20]) {
		t.Fatalf("error leaks private key material: %v", err)
	}
	if _, err := LoadPrivateKey("not pem"); err == nil {
		t.Fatalf("invalid pem should error")
	}
}

func TestParseRouterFileEmptyAnnotations(t *testing.T) {
	dir := t.TempDir()
	src := `package router

// @api
// @get
func Bad() {}

// @api Demo
// @get /demo
func Good() {}
`
	path := filepath.Join(dir, "router.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := ParseRouterFile(path)
	if err != nil {
		t.Fatalf("ParseRouterFile error: %v", err)
	}
	if len(f.Funcs) != 1 || f.Funcs[0].FuncName != "Good" || f.Funcs[0].URL != "/demo" {
		t.Fatalf("unexpected funcs: %+v", f.Funcs)
	}
}
