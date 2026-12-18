package certificate

import (
	"crypto/tls"
	"os"
	"path/filepath"
	"testing"
)

// The operator makes a certificate of itself.
//
// The operator is what runs the work of the machine, and an operator
// that refuses to start because nobody made the certificate is an
// operator that does nothing at all.
func TestTheCertificateIsMade(t *testing.T) {
	dir := t.TempDir()

	if err := Make(dir, "aipdlc-operator-webhook", "aipdlc"); err != nil {
		t.Fatalf("the certificate cannot be made: %v", err)
	}

	for _, name := range []string{"tls.crt", "tls.key"} {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("the file %s is not there: %v", name, err)
		}
	}
}

// The certificate is a certificate of the service of the operator.
//
// The webhook is asked by the cluster through the service, and the
// certificate has to carry the name of the service — a certificate
// without it is a certificate of nothing.
func TestTheCertificateCarriesTheNameOfTheService(t *testing.T) {
	dir := t.TempDir()
	if err := Make(dir, "aipdlc-operator-webhook", "aipdlc"); err != nil {
		t.Fatal(err)
	}

	pair, err := tls.LoadX509KeyPair(
		filepath.Join(dir, "tls.crt"),
		filepath.Join(dir, "tls.key"))
	if err != nil {
		t.Fatalf("the certificate cannot be read: %v", err)
	}
	if len(pair.Certificate) == 0 {
		t.Fatal("the certificate is empty")
	}

	leaf, err := parseLeaf(pair.Certificate[0])
	if err != nil {
		t.Fatalf("the certificate cannot be read: %v", err)
	}

	found := false
	for _, name := range leaf.DNSNames {
		if name == "aipdlc-operator-webhook.aipdlc.svc" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("the certificate must carry the name of the service, got %v", leaf.DNSNames)
	}
}

// The key of the certificate is not readable by the others.
//
// The key of the certificate of the operator is the key of the
// operator, and a key that everybody may read is a key that everybody
// has.
func TestTheKeyIsNotReadableByTheOthers(t *testing.T) {
	dir := t.TempDir()
	if err := Make(dir, "aipdlc-operator-webhook", "aipdlc"); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(filepath.Join(dir, "tls.key"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("the key must not be readable by the others, got %o", info.Mode().Perm())
	}
}
