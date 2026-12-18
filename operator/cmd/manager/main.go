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
	"flag"
	"fmt"
	"os"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/webhook"

	"opencode-initializer/operator/api/v1alpha1"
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
	flag.StringVar(&image, "agent-image", "ghcr.io/anthropics-ai/claude-code:latest",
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

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme:                 scheme,
		Metrics:                metricsserver.Options{BindAddress: metricsAddr},
		HealthProbeBindAddress: probeAddr,
		WebhookServer: webhook.NewServer(webhook.Options{
			Port:    webhookPort,
			CertDir: webhookCertDir,
		}),
	})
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

	if err := (&controller.TaskReconciler{
		Client:    mgr.GetClient(),
		Clientset: clientset,
		Scheme:    mgr.GetScheme(),
		Namespace: namespace,
		Image:     image,
	}).SetupWithManager(mgr); err != nil {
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
	if err := mgr.Start(ctrl.SetupSignalHandler()); err != nil {
		setupLog.Error(err, "the operator of the machine cannot run")
		os.Exit(1)
	}
	fmt.Println("the operator of the machine has stopped")
}
