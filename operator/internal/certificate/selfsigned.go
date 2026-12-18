// Package certificate makes the certificate of the webhook of the
// operator.
//
// The webhook of the operator needs a certificate that the cluster
// signs, and the certificate is made by the person who installs the
// operator. An operator that refuses to start because nobody made the
// certificate is an operator that does nothing at all — and the
// operator is what runs the work of the machine.
//
// So the operator makes a certificate of its own when there is none: a
// certificate of itself, signed by itself, for the name of the service
// of the operator. The cluster does not trust it, and the webhook that
// the cluster trusts is the one that the person of the machine makes.
//
// The certificate is made once, when the operator starts, and it lives
// in the temporary directory of the pod: it is not a secret that outlives
// the pod.
package certificate

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

// Make writes a certificate of the operator into the directory.
//
// The directory is made when it is not there. The names of the files
// are the names that the server of the webhooks of the cluster reads:
// the certificate is tls.crt and the key is tls.key.
func Make(dir string, service string, namespace string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return err
	}

	now := time.Now()
	template := x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			Organization: []string{"the operator of the machine"},
			CommonName:   fmt.Sprintf("%s.%s.svc", service, namespace),
		},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(1, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		DNSNames: []string{
			service,
			fmt.Sprintf("%s.%s", service, namespace),
			fmt.Sprintf("%s.%s.svc", service, namespace),
			fmt.Sprintf("%s.%s.svc.cluster.local", service, namespace),
		},
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
	}

	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		return err
	}

	certificateOut, err := os.OpenFile(filepath.Join(dir, "tls.crt"),
		os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer certificateOut.Close()

	if err := pem.Encode(certificateOut, &pem.Block{Type: "CERTIFICATE", Bytes: der}); err != nil {
		return err
	}

	keyOut, err := os.OpenFile(filepath.Join(dir, "tls.key"),
		os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer keyOut.Close()

	return pem.Encode(keyOut, &pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	})
}

// parseLeaf reads the certificate of the pair.
func parseLeaf(der []byte) (*x509.Certificate, error) {
	return x509.ParseCertificate(der)
}
