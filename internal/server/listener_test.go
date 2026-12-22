package server

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWrapControlTLS_PlaintextFallback(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	got, err := wrapControlTLS(ln, "", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != ln {
		t.Fatalf("expected original listener when cert/key are empty")
	}
}

func TestWrapControlTLS_MismatchedArgs(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	if _, err := wrapControlTLS(ln, "cert.pem", ""); err == nil {
		t.Fatalf("expected error when only tls-cert is set")
	}
	if _, err := wrapControlTLS(ln, "", "key.pem"); err == nil {
		t.Fatalf("expected error when only tls-key is set")
	}
}

func TestWrapControlTLS_ValidHandshake(t *testing.T) {
	certPath, keyPath := writeTestCertPair(t)

	base, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	tlsLn, err := wrapControlTLS(base, certPath, keyPath)
	if err != nil {
		base.Close()
		t.Fatalf("wrapControlTLS: %v", err)
	}
	defer tlsLn.Close()

	errCh := make(chan error, 1)
	go func() {
		conn, acceptErr := tlsLn.Accept()
		if acceptErr != nil {
			errCh <- acceptErr
			return
		}
		defer conn.Close()
		// Force TLS handshake completion on the server side
		if tc, ok := conn.(*tls.Conn); ok {
			errCh <- tc.Handshake()
			return
		}
		errCh <- nil
	}()

	clientConn, err := tls.Dial("tcp", tlsLn.Addr().String(), &tls.Config{
		InsecureSkipVerify: true,
		MinVersion:         tls.VersionTLS12,
	})
	if err != nil {
		t.Fatalf("tls.Dial: %v", err)
	}
	clientConn.Close()

	if serverErr := <-errCh; serverErr != nil {
		t.Fatalf("server handshake failed: %v", serverErr)
	}
}

func writeTestCertPair(t *testing.T) (string, string) {
	t.Helper()

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Minute),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}

	derBytes, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}

	keyBytes, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}

	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: derBytes})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes})

	if err := os.WriteFile(certPath, certPEM, 0o600); err != nil {
		t.Fatalf("write cert: %v", err)
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}

	return certPath, keyPath
}
