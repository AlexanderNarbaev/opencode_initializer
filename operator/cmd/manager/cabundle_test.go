package main

import (
	"context"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	admissionv1 "k8s.io/api/admissionregistration/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"opencode-initializer/operator/internal/certificate"
)

// The cluster is told to trust the certificate of the operator.
//
// The operator made a certificate of itself, and the cluster does not
// trust a certificate that it did not make. Without this the webhook is
// written down and does not work: the cluster tries to reach the
// webhook, the certificate is not trusted, the connection fails — and
// because the failure policy is Ignore, the cluster carries on and the
// person sees nothing but a line in the log of the operator.
func TestTheClusterIsToldToTrustTheCertificate(t *testing.T) {
	dir := t.TempDir()
	if err := certificate.Make(dir, "aipdlc-operator-webhook", "aipdlc"); err != nil {
		t.Fatalf("the certificate cannot be made: %v", err)
	}

	name := "aipdlc-operator-webhook"
	clientset := fake.NewSimpleClientset(&admissionv1.MutatingWebhookConfiguration{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Webhooks: []admissionv1.MutatingWebhook{{
			Name: "restart.aipdlc.opencode-initializer.dev",
		}},
	})

	if err := publishCABundle(context.Background(), clientset, name, dir); err != nil {
		t.Fatalf("the bundle cannot be written: %v", err)
	}

	configuration, err := clientset.AdmissionregistrationV1().
		MutatingWebhookConfigurations().Get(context.Background(), name, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(configuration.Webhooks) == 0 {
		t.Fatal("the configuration of the webhook has no webhook")
	}

	// The bundle is the certificate the way it is written: in PEM.
	//
	// The bare bytes of the certificate are DER, and DER in the bundle
	// is a bundle that the cluster cannot parse: the cluster says
	// "unable to parse bytes as PEM block" and does not call the
	// webhook at all.
	bundle := configuration.Webhooks[0].ClientConfig.CABundle
	if len(bundle) == 0 {
		t.Fatal("the bundle of the certificate is empty")
	}
	if block, _ := pem.Decode(bundle); block == nil {
		t.Fatalf("the bundle must be PEM, got %q", string(bundle[:min(40, len(bundle))]))
	}

	// The bundle is the certificate that the operator serves with.
	raw, err := os.ReadFile(filepath.Join(dir, "tls.crt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(bundle) != string(raw) {
		t.Fatal("the bundle must be the certificate of the operator")
	}
}

// The bundle that is already written is not written again.
func TestTheBundleThatIsAlreadyThereIsNotWrittenAgain(t *testing.T) {
	dir := t.TempDir()
	if err := certificate.Make(dir, "aipdlc-operator-webhook", "aipdlc"); err != nil {
		t.Fatalf("the certificate cannot be made: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "tls.crt"))
	if err != nil {
		t.Fatal(err)
	}

	name := "aipdlc-operator-webhook"
	clientset := fake.NewSimpleClientset(&admissionv1.MutatingWebhookConfiguration{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Webhooks: []admissionv1.MutatingWebhook{{
			Name:         "restart.aipdlc.opencode-initializer.dev",
			ClientConfig: admissionv1.WebhookClientConfig{CABundle: raw},
		}},
	})

	if err := publishCABundle(context.Background(), clientset, name, dir); err != nil {
		t.Fatalf("the bundle must not be written again: %v", err)
	}
}

// min says the smaller of the two numbers.
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
