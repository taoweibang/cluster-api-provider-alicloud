/*
Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	_ "net/http/pprof"
	"os"
	"time"

	"github.com/spf13/pflag"
	"k8s.io/apimachinery/pkg/runtime"
	cgscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/leaderelection/resourcelock"
	"k8s.io/component-base/logs"
	v1 "k8s.io/component-base/logs/api/v1"
	_ "k8s.io/component-base/logs/json/register"
	"k8s.io/klog/v2"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/webhook"

	controlplanev1 "sigs.k8s.io/cluster-api/api/controlplane/kubeadm/v1beta2"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util/flags"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/controllers"
	ackv1beta2 "sigs.k8s.io/cluster-api-provider-alicloud/v2/controlplane/ack/api/v1beta2"
	ackcontrollers "sigs.k8s.io/cluster-api-provider-alicloud/v2/controlplane/ack/controllers"
	ackwebhooks "sigs.k8s.io/cluster-api-provider-alicloud/v2/controlplane/ack/webhooks"
	expinfrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/exp/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/exp/controlleridentitycreator"
	expcontrollers "sigs.k8s.io/cluster-api-provider-alicloud/v2/exp/controllers"
	expwebhooks "sigs.k8s.io/cluster-api-provider-alicloud/v2/exp/webhooks"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/feature"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/logger"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/record"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/version"
	capaliwebhooks "sigs.k8s.io/cluster-api-provider-alicloud/v2/webhooks"
)

var (
	scheme   = runtime.NewScheme()
	setupLog = logger.NewLogger(ctrl.Log.WithName("setup"))
)

func init() {
	_ = cgscheme.AddToScheme(scheme)
	_ = clusterv1.AddToScheme(scheme)
	_ = controlplanev1.AddToScheme(scheme)
	_ = infrav1.AddToScheme(scheme)
	// ACK managed cluster schemes (always registered so CRDs are available).
	_ = ackv1beta2.AddToScheme(scheme)
	_ = expinfrav1.AddToScheme(scheme)
	// +kubebuilder:scaffold:scheme
}

var (
	enableLeaderElection        bool
	leaderElectionLeaseDuration time.Duration
	leaderElectionRenewDeadline time.Duration
	leaderElectionRetryPeriod   time.Duration
	leaderElectionNamespace     string
	watchNamespace              string
	watchFilterValue            string
	profilerAddress             string
	alicloudClusterConcurrency  int
	alicloudMachineConcurrency  int
	syncPeriod                  time.Duration
	webhookPort                 int
	webhookCertDir              string
	healthAddr                  string

	logOptions     = logs.NewOptions()
	managerOptions = flags.ManagerOptions{}
)

// +kubebuilder:rbac:groups=authentication.k8s.io,resources=tokenreviews,verbs=create
// +kubebuilder:rbac:groups=authorization.k8s.io,resources=subjectaccessreviews,verbs=create

func main() {
	setupLog.Info("starting cluster-api-provider-alicloud", "version", version.Get().String())
	initFlags(pflag.CommandLine)
	pflag.CommandLine.AddGoFlagSet(flag.CommandLine)
	pflag.Parse()

	if err := v1.ValidateAndApply(logOptions, nil); err != nil {
		setupLog.Error(err, "unable to start manager, invalid log options")
		os.Exit(1)
	}

	ctrl.SetLogger(klog.Background())

	ctx := ctrl.SetupSignalHandler()

	if profilerAddress != "" {
		setupLog.Info("Profiler listening for requests", "profiler-address", profilerAddress)
		go func() {
			server := &http.Server{
				Addr:              profilerAddress,
				ReadHeaderTimeout: 3 * time.Second,
			}
			_ = server.ListenAndServe()
		}()
	}

	var watchNamespaces map[string]cache.Config
	if watchNamespace != "" {
		watchNamespaces = map[string]cache.Config{
			watchNamespace: {},
		}
	}

	tlsOptions, metricsOptions, err := flags.GetManagerOptions(managerOptions)
	if err != nil {
		setupLog.Error(err, "unable to parse manager options")
		os.Exit(1)
	}

	var metricsOpts metricsserver.Options
	if metricsOptions != nil {
		metricsOpts = *metricsOptions
	}

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme:                     scheme,
		Cache:                      cache.Options{DefaultNamespaces: watchNamespaces, SyncPeriod: &syncPeriod},
		LeaderElection:             enableLeaderElection,
		LeaderElectionID:           "controller-leader-elect-capali",
		LeaderElectionResourceLock: resourcelock.LeasesResourceLock,
		LeaseDuration:              &leaderElectionLeaseDuration,
		RenewDeadline:              &leaderElectionRenewDeadline,
		RetryPeriod:                &leaderElectionRetryPeriod,
		LeaderElectionNamespace:    leaderElectionNamespace,
		HealthProbeBindAddress:     healthAddr,
		WebhookServer: webhook.NewServer(webhook.Options{
			Port:    webhookPort,
			CertDir: webhookCertDir,
			TLSOpts: tlsOptions,
		}),
		Metrics: metricsOpts,
	})
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}

	record.InitFromRecorder(mgr.GetEventRecorderFor("alicloud-controller"))

	setupReconcilersAndWebhooks(ctx, mgr)

	if feature.Gates.Enabled(feature.AutoControllerIdentityCreator) {
		setupLog.Info("AutoControllerIdentityCreator enabled")
		if err := (&controlleridentitycreator.AliCloudControllerIdentityReconciler{
			Client:           mgr.GetClient(),
			Log:              ctrl.Log.WithName("controllers").WithName("AliCloudControllerIdentity"),
			WatchFilterValue: watchFilterValue,
		}).SetupWithManager(ctx, mgr, controller.Options{MaxConcurrentReconciles: alicloudClusterConcurrency}); err != nil {
			setupLog.Error(err, "unable to create controller", "controller", "AliCloudControllerIdentity")
			os.Exit(1)
		}
	}

	if feature.Gates.Enabled(feature.ACK) {
		setupACKReconcilersAndWebhooks(ctx, mgr)
	}

	// +kubebuilder:scaffold:builder
	if err := mgr.AddHealthzCheck("healthz", mgr.GetWebhookServer().StartedChecker()); err != nil {
		setupLog.Error(err, "unable to create health check")
		os.Exit(1)
	}
	if err := mgr.AddReadyzCheck("readyz", mgr.GetWebhookServer().StartedChecker()); err != nil {
		setupLog.Error(err, "unable to create ready check")
		os.Exit(1)
	}

	setupLog.Info("starting manager", "version", version.Get().String())
	if err := mgr.Start(ctx); err != nil {
		setupLog.Error(err, "problem running manager")
		os.Exit(1)
	}
}

func setupACKReconcilersAndWebhooks(ctx context.Context, mgr ctrl.Manager) {
	if err := (&controllers.AliCloudManagedClusterReconciler{
		Client:           mgr.GetClient(),
		Recorder:         mgr.GetEventRecorderFor("alicloudmanagedcluster-controller"),
		WatchFilterValue: watchFilterValue,
	}).SetupWithManager(ctx, mgr, controller.Options{MaxConcurrentReconciles: alicloudClusterConcurrency}); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AliCloudManagedCluster")
		os.Exit(1)
	}

	if err := (&ackcontrollers.AliCloudManagedControlPlaneReconciler{
		Client:           mgr.GetClient(),
		Recorder:         mgr.GetEventRecorderFor("alicloudmanagedcontrolplane-controller"),
		WatchFilterValue: watchFilterValue,
	}).SetupWithManager(ctx, mgr, controller.Options{MaxConcurrentReconciles: alicloudClusterConcurrency}); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AliCloudManagedControlPlane")
		os.Exit(1)
	}

	if feature.Gates.Enabled(feature.MachinePool) {
		if err := (&expcontrollers.AliCloudManagedMachinePoolReconciler{
			Client:           mgr.GetClient(),
			Recorder:         mgr.GetEventRecorderFor("alicloudmanagedmachinepool-controller"),
			WatchFilterValue: watchFilterValue,
		}).SetupWithManager(ctx, mgr, controller.Options{MaxConcurrentReconciles: alicloudMachineConcurrency}); err != nil {
			setupLog.Error(err, "unable to create controller", "controller", "AliCloudManagedMachinePool")
			os.Exit(1)
		}
	}

	setupACKWebhooks(mgr)
}

func setupACKWebhooks(mgr ctrl.Manager) {
	if err := (&ackwebhooks.AliCloudManagedControlPlaneWebhook{}).SetupWebhookWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create webhook", "webhook", "AliCloudManagedControlPlane")
		os.Exit(1)
	}

	if feature.Gates.Enabled(feature.MachinePool) {
		if err := (&expwebhooks.AliCloudManagedMachinePoolWebhook{}).SetupWebhookWithManager(mgr); err != nil {
			setupLog.Error(err, "unable to create webhook", "webhook", "AliCloudManagedMachinePool")
			os.Exit(1)
		}
	}
}

func setupReconcilersAndWebhooks(ctx context.Context, mgr ctrl.Manager) {
	if err := (&controllers.AliCloudClusterReconciler{
		Client:           mgr.GetClient(),
		Recorder:         mgr.GetEventRecorderFor("alicloudcluster-controller"),
		WatchFilterValue: watchFilterValue,
	}).SetupWithManager(ctx, mgr, controller.Options{MaxConcurrentReconciles: alicloudClusterConcurrency}); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AliCloudCluster")
		os.Exit(1)
	}

	if err := (&controllers.AliCloudMachineReconciler{
		Client:           mgr.GetClient(),
		Recorder:         mgr.GetEventRecorderFor("alicloudmachine-controller"),
		WatchFilterValue: watchFilterValue,
	}).SetupWithManager(ctx, mgr, controller.Options{MaxConcurrentReconciles: alicloudMachineConcurrency}); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AliCloudMachine")
		os.Exit(1)
	}

	if err := (&controllers.AliCloudMachineTemplateReconciler{
		Client:           mgr.GetClient(),
		WatchFilterValue: watchFilterValue,
	}).SetupWithManager(ctx, mgr, controller.Options{MaxConcurrentReconciles: 1}); err != nil {
		setupLog.Error(err, "unable to create controller", "controller", "AliCloudMachineTemplate")
		os.Exit(1)
	}

	setupWebhooks(mgr)
}

func setupWebhooks(mgr ctrl.Manager) {
	if err := (&capaliwebhooks.AliCloudClusterWebhook{}).SetupWebhookWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create webhook", "webhook", "AliCloudCluster")
		os.Exit(1)
	}
	if err := (&capaliwebhooks.AliCloudMachineWebhook{}).SetupWebhookWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create webhook", "webhook", "AliCloudMachine")
		os.Exit(1)
	}
	if err := (&capaliwebhooks.AliCloudMachineTemplateWebhook{}).SetupWebhookWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create webhook", "webhook", "AliCloudMachineTemplate")
		os.Exit(1)
	}
	if err := (&capaliwebhooks.AliCloudClusterControllerIdentityWebhook{}).SetupWebhookWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create webhook", "webhook", "AliCloudClusterControllerIdentity")
		os.Exit(1)
	}
	if err := (&capaliwebhooks.AliCloudClusterStaticIdentityWebhook{}).SetupWebhookWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create webhook", "webhook", "AliCloudClusterStaticIdentity")
		os.Exit(1)
	}
	if err := (&capaliwebhooks.AliCloudClusterRoleIdentityWebhook{}).SetupWebhookWithManager(mgr); err != nil {
		setupLog.Error(err, "unable to create webhook", "webhook", "AliCloudClusterRoleIdentity")
		os.Exit(1)
	}
}

func initFlags(fs *pflag.FlagSet) {
	v1.AddFlags(logOptions, fs)
	flags.AddManagerOptions(fs, &managerOptions)
	feature.MutableGates.AddFlag(fs)

	fs.BoolVar(&enableLeaderElection, "leader-elect", false, "Enable leader election for controller manager.")
	fs.DurationVar(&leaderElectionLeaseDuration, "leader-elect-lease-duration", 15*time.Second, "Interval between leader election renewals.")
	fs.DurationVar(&leaderElectionRenewDeadline, "leader-elect-renew-deadline", 10*time.Second, "Duration that non-leader candidates wait to force acquire leadership.")
	fs.DurationVar(&leaderElectionRetryPeriod, "leader-elect-retry-period", 2*time.Second, "Duration between retries of leader election.")
	fs.StringVar(&leaderElectionNamespace, "leader-election-namespace", "", "Namespace to perform leader election in. Defaults to the pod namespace.")
	fs.StringVar(&watchNamespace, "namespace", "", "Namespace the controller watches for updates. If unset, all namespaces are watched.")
	fs.StringVar(&watchFilterValue, "watch-filter", "", fmt.Sprintf("Label value that the controller watches to reconcile cluster-api objects. Label key is always %s.", clusterv1.WatchLabel))
	fs.StringVar(&profilerAddress, "profiler-address", "", "Bind address to expose the pprof profiler.")
	fs.IntVar(&alicloudClusterConcurrency, "alicloudcluster-concurrency", 5, "Number of AliCloudClusters to process simultaneously.")
	fs.IntVar(&alicloudMachineConcurrency, "alicloudmachine-concurrency", 10, "Number of AliCloudMachines to process simultaneously.")
	fs.DurationVar(&syncPeriod, "sync-period", 10*time.Minute, "Minimum interval at which watched resources are reconciled.")
	fs.IntVar(&webhookPort, "webhook-port", 9443, "Webhook server port.")
	fs.StringVar(&webhookCertDir, "webhook-cert-dir", "/tmp/k8s-webhook-server/serving-certs", "Webhook cert dir.")
	fs.StringVar(&healthAddr, "health-addr", ":9440", "The address the health endpoint binds to.")
}
