// Command manager is the operator of the machine.
//
// The operator watches the tasks of the work and runs them: each task
// gets a pod of its own with the agent that the task names, and the
// status of the task says what came of it.
//
// The operator is the executor of the cluster. The protocol of the run
// is the same on the machine of the person and in the cluster, and the
// lessons of the machine are the same lessons: a task that was done in
// one place is a task that the other place can read.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/webhook"

	"opencode-initializer/operator/api/v1alpha1"
	"opencode-initializer/operator/internal/certificate"
	"opencode-initializer/operator/internal/controller"
)

var (
	scheme   = runtime.NewScheme()
	setupLog = ctrl.Log.WithName("setup")
)

func init() {
	utilRuntimeMust(clientgoscheme.AddToScheme(scheme))
	utilRuntimeMust(v1alpha1.AddToScheme(scheme))
}

// utilRuntimeMust panics when the scheme cannot be built.
//
// The scheme is built out of the types of the project and the types of
// the cluster. A scheme that cannot be built is a program that cannot
// work, and a program that cannot work is not started.
func utilRuntimeMust(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	var metricsAddr string
	var probeAddr string
	var namespace string
	var image string

	flag.StringVar(&metricsAddr, "metrics-bind-address", "127.0.0.1:8080",
		"The address the metric endpoint of the operator binds to.")
	flag.StringVar(&probeAddr, "health-probe-bind-address", ":8081",
		"The address the probe endpoint of the operator binds to.")
	flag.StringVar(&namespace, "namespace", "",
		"The namespace the pods of the agent are made in. The namespace of the operator when it is empty.")
	// The image of the agent is the image of the agent of this project.
	//
	// The default is not the image of another project: an operator that
	// is installed without the manifest of the project pulls the image of
	// somebody else, and the work of the machine runs in it.
	flag.StringVar(&image, "agent-image", "ghcr.io/alexandernarbaev/opencode_initializer-agent:latest",
		"The image of the agent that does the tasks.")

	opts := zap.Options{Development: true}
	opts.BindFlags(flag.CommandLine)
	flag.Parse()

	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&opts)))

	// The webhook of the operator.
	//
	// The webhook is how the operator hears about the pods that died
	// with their node. Without it the job of the agent waits for ever:
	// the job is there, and nothing is running in it.
	webhookPort := 9443
	webhookCertDir := "/tmp/k8s-webhook-server/serving-certs"
	webhookService := "aipdlc-operator-webhook"
	clusterCertDir := "/tmp/k8s-webhook-server/cluster-certs"

	options := ctrl.Options{
		Scheme:                 scheme,
		Metrics:                metricsserver.Options{BindAddress: metricsAddr},
		HealthProbeBindAddress: probeAddr,
	}

	// The webhook of the operator is there when the certificate of the
	// webhook is there.
	//
	// The webhook needs a certificate that the cluster signs, and the
	// certificate is made by the person who installs the operator. An
	// operator without the certificate runs without the webhook and
	// says so: an operator that refuses to start because nobody made
	// the certificate is an operator that does nothing at all.
	//
	// The webhook is not the whole work: it is the way the operator
	// hears about the pods that died with their node. Without it the
	// operator does everything else, and the work that waits for the
	// webhook is said in the log.
	// The certificate of the webhook is two files: the certificate of
	// the operator and the key of it. One of them without the other is
	// not a certificate, and a webhook that starts with one of them is
	// a webhook that cannot serve.
	certificateThere := true
	for _, name := range []string{"tls.crt", "tls.key"} {
		if _, err := os.Stat(filepath.Join(webhookCertDir, name)); err != nil {
			certificateThere = false
			break
		}
	}

	if !certificateThere {
		// The certificate of the cluster wins over the certificate of
		// the operator.
		//
		// The certificate of the cluster is made by the person who
		// installs the operator, and the cluster trusts that one. It
		// is mounted beside the place where the operator writes its
		// own, and it is copied over when it is there.
		if copied := copyClusterCertificate(clusterCertDir, webhookCertDir); copied {
			setupLog.Info("the certificate of the cluster was used",
				"certificates", webhookCertDir)
		} else {
			// The operator makes a certificate of itself when there is
			// none.
			//
			// The webhook works, and the cluster does not trust the
			// certificate — and the person of the machine knows that
			// from the log.
			if err := certificate.Make(webhookCertDir, webhookService, namespace); err != nil {
				setupLog.Error(err, "the certificate of the operator cannot be made")
				os.Exit(1)
			}
			setupLog.Info("the certificate of the operator was made by the operator itself",
				"certificates", webhookCertDir,
				"note", "the certificate of the cluster is made by the person who installs the operator")
		}
	}

	options.WebhookServer = webhook.NewServer(webhook.Options{
		Port:    webhookPort,
		CertDir: webhookCertDir,
	})

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), options)
	if err != nil {
		setupLog.Error(err, "the manager cannot be built")
		os.Exit(1)
	}

	// The plain client of the cluster is made apart from the client of
	// the controller: the log of a pod of the checks is read through
	// it, and the answer of the checks is in that log.
	clientset, err := kubernetes.NewForConfig(ctrl.GetConfigOrDie())
	if err != nil {
		setupLog.Error(err, "the client of the cluster cannot be made")
		os.Exit(1)
	}

	// The cluster is told that it may trust the certificate of the
	// operator.
	//
	// The operator made a certificate of itself, and the cluster does
	// not trust a certificate that it did not make. Without this the
	// webhook is written down and does not work: the cluster tries to
	// reach the webhook, the certificate is not trusted, the connection
	// fails — and because the failure policy is Ignore, the cluster
	// carries on and the person sees nothing but a line in the log.
	//
	// The bundle is written before the manager starts: the client of
	// the cluster is a plain client and does not wait for the cache.
	if err := publishCABundle(context.Background(), clientset,
		"aipdlc-operator-webhook", webhookCertDir); err != nil {
		// The webhook that is not trusted is not a reason to stop: the
		// operator does everything else, and the person reads the log.
		setupLog.Error(err, "the cluster was not told to trust the certificate of the operator")
	} else {
		setupLog.Info("the cluster trusts the certificate of the operator",
			"webhook", "aipdlc-operator-webhook")
	}

	reconciler := &controller.TaskReconciler{
		Client:    mgr.GetClient(),
		Clientset: clientset,
		Scheme:    mgr.GetScheme(),
		Namespace: namespace,
		Image:     image,
		Recorder:  mgr.GetEventRecorderFor("aipdlc-operator"),
	}

	if err := reconciler.SetupWithManager(mgr); err != nil {
		setupLog.Error(err, "the controller of the tasks cannot be built")
		os.Exit(1)
	}

	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "the check of the health cannot be added")
		os.Exit(1)
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		setupLog.Error(err, "the check of the readiness cannot be added")
		os.Exit(1)
	}

	setupLog.Info("the operator of the machine is starting")
	// The resources of the cluster are brought to the shape of the
	// contract before the operator reads them.
	//
	// A resource that was written before the contract changed keeps the
	// old shape, and the operator reads it and does not understand what
	// it reads: the resource is there, and the field that carries the
	// new thing is empty. The migration fills that field with the value
	// that the migration says, and only when it is empty — a value that
	// a person wrote is not touched.
	//
	// The migration runs after the cache of the cluster is started: the
	// resources are read through the cache, and the cache is not there
	// before the manager starts.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		// The cache needs a moment to fill itself after the manager
		// starts.
		time.Sleep(2 * time.Second)
		changed, err := reconciler.Migrate(ctx)
		if err != nil {
			setupLog.Error(err, "the resources of the cluster cannot be brought to the new shape")
			return
		}
		if changed > 0 {
			setupLog.Info("the resources of the cluster were brought to the new shape", "changed", changed)
		}
	}()

	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		setupLog.Error(err, "the operator of the machine cannot run")
		os.Exit(1)
	}
	fmt.Println("the operator of the machine has stopped")
}

// copyClusterCertificate copies the certificate of the cluster over the
// place where the operator writes its own.
//
// The certificate of the cluster is the one the cluster trusts, and it
// is the one that has to be there. The copy is made only when both of
// its files are there: half a certificate is not a certificate.
func copyClusterCertificate(from string, to string) bool {
	certificate, err := os.ReadFile(filepath.Join(from, "tls.crt"))
	if err != nil {
		return false
	}
	key, err := os.ReadFile(filepath.Join(from, "tls.key"))
	if err != nil {
		return false
	}

	if err := os.WriteFile(filepath.Join(to, "tls.crt"), certificate, 0o600); err != nil {
		return false
	}
	if err := os.WriteFile(filepath.Join(to, "tls.key"), key, 0o600); err != nil {
		return false
	}
	return true
}
