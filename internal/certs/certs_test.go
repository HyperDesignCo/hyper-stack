package certs

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
)

func TestLeafChainsToCAAndIsIdempotent(t *testing.T) {
	ca := t.TempDir()
	out := t.TempDir()
	caPath, err := EnsureCA(ca)
	if err != nil {
		t.Fatal(err)
	}
	cert, key, err := EnsureLeaf(ca, out, "bazooka.test")
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(cert)

	caPEM, _ := os.ReadFile(caPath)
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(caPEM)
	p, _ := pem.Decode(before)
	leaf, err := x509.ParseCertificate(p.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := leaf.Verify(x509.VerifyOptions{DNSName: "bazooka.test", Roots: pool}); err != nil {
		t.Fatalf("leaf does not verify: %v", err)
	}

	if _, _, err := EnsureLeaf(ca, out, "bazooka.test"); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(cert); string(after) != string(before) {
		t.Fatal("certificate was re-issued")
	}
	if _, err := os.Stat(filepath.Clean(key)); err != nil {
		t.Fatal(err)
	}
}

func TestLeafWithoutCAFailsClearly(t *testing.T) {
	if _, _, err := EnsureLeaf(t.TempDir(), t.TempDir(), "x.test"); err == nil {
		t.Fatal("expected error")
	}
}

// The CA is trusted by the whole machine, so it must be unable to vouch for
// anything except .test names.
func TestCACannotVouchForRealWebsites(t *testing.T) {
	ca := t.TempDir()
	caPath, err := EnsureCA(ca)
	if err != nil {
		t.Fatal(err)
	}
	caPEM, _ := os.ReadFile(caPath)
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(caPEM)

	issue := func(domain string) *x509.Certificate {
		certPath, _, err := EnsureLeaf(ca, t.TempDir(), domain)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(certPath)
		p, _ := pem.Decode(b)
		leaf, err := x509.ParseCertificate(p.Bytes)
		if err != nil {
			t.Fatal(err)
		}
		return leaf
	}

	good := issue("blog.test")
	if _, err := good.Verify(x509.VerifyOptions{DNSName: "blog.test", Roots: pool}); err != nil {
		t.Fatalf("a .test certificate must verify: %v", err)
	}
	bad := issue("google.com")
	if _, err := bad.Verify(x509.VerifyOptions{DNSName: "google.com", Roots: pool}); err == nil {
		t.Fatal("the CA vouched for google.com: it must be restricted to .test")
	}
}

func TestNetworkCAOnlyVouchesForLocalNames(t *testing.T) {
	ca := t.TempDir()
	caPath, err := EnsureNetworkCA(ca, "Hyper Stack on PC-7")
	if err != nil {
		t.Fatal(err)
	}
	read := func(p string) *x509.Certificate {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		block, _ := pem.Decode(b)
		c, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	root := read(caPath)
	if root.Subject.CommonName != "Hyper Stack on PC-7" || len(root.ExcludedIPRanges) != 2 {
		t.Errorf("%v, excluded %v", root.Subject, root.ExcludedIPRanges)
	}
	pool := x509.NewCertPool()
	pool.AddCert(root)
	for name, ok := range map[string]bool{"shop.local": true, "shop.test": false, "example.com": false} {
		p, _, err := EnsureLeaf(ca, t.TempDir(), name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := read(p).Verify(x509.VerifyOptions{Roots: pool, DNSName: name}); (err == nil) != ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}
