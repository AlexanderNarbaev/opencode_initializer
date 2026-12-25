package main

import (
	"context"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// publishCABundle tells the cluster that it may trust the certificate of
// the operator.
//
// The operator makes a certificate of itself when the person who installs
// it did not make one, and the cluster does not trust a certificate that
// it did not make: the cluster has to be told that the certificate of the
// operator is the certificate that signs the answers of the webhook.
//
// Without that the webhook is written down and does not work: the cluster
// tries to reach the webhook, the certificate is not trusted, the
// connection fails — and because the failure policy is Ignore, the
// cluster carries on and the person sees nothing but a line in the log of
// the operator.
//
// The bundle of the certificate is written into the configuration of the
// webhook that the operator serves, and only that one.
func publishCABundle(ctx context.Context, clientset kubernetes.Interface, name, certDir string) error {
	raw, err := os.ReadFile(filepath.Join(certDir, "tls.crt"))
	if err != nil {
		return fmt.Errorf("the certificate of the operator cannot be read: %w", err)
	}

	if block, _ := pem.Decode(raw); block == nil {
		return fmt.Errorf("the certificate of the operator is not PEM")
	}
	// The bundle is the certificate the way it is written: in PEM.
	//
	// The cluster reads the bundle as PEM — the same bytes that the
	// file holds. The bare bytes of the certificate are DER, and DER in
	// the bundle is a bundle that the cluster cannot parse: the webhook
	// is written down and does not work, and because the failure policy
	// is Ignore the cluster carries on and says nothing.
	bundle := raw

	configuration, err := clientset.AdmissionregistrationV1().
		MutatingWebhookConfigurations().Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("the configuration of the webhook cannot be read: %w", err)
	}

	// The bundle is the same for every webhook of the configuration: the
	// operator serves all of them with one certificate.
	changed := false
	for i := range configuration.Webhooks {
		if string(configuration.Webhooks[i].ClientConfig.CABundle) == string(bundle) {
			continue
		}
		configuration.Webhooks[i].ClientConfig.CABundle = bundle
		changed = true
	}
	if !changed {
		return nil
	}

	if _, err := clientset.AdmissionregistrationV1().
		MutatingWebhookConfigurations().Update(ctx, configuration, metav1.UpdateOptions{}); err != nil {
		return fmt.Errorf("the bundle of the certificate cannot be written: %w", err)
	}
	return nil
}
