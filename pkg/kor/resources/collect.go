package resources

import (
	"fmt"
	"os"

	apiextensionsclientset "k8s.io/apiextensions-api/pkg/client/clientset/clientset"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

// NamespacedCollectors returns a collector for every supported built-in
// namespaced resource. Lookups shared between namespaces are done once per call.
func NamespacedCollectors(clientset kubernetes.Interface, filterOpts *filters.Options, opts common.Opts) []core.NamespacedCollector {
	pvSecrets := persistentVolumeSecretsOnce(filterOpts.RequestContext(), clientset)
	clusterRoleNames := existingClusterRoleNamesOnce(filterOpts.RequestContext(), clientset)

	return []core.NamespacedCollector{
		{Kind: "configmap", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedCMs(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "service", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedSVCs(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "secret", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedSecrets(clientset, namespace, pvSecrets, filterOpts, opts)
		}},
		{Kind: "serviceaccount", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedServiceAccounts(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "deployment", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedDeployments(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "statefulset", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedStatefulSets(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "role", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedRoles(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "horizontalpodautoscaler", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedHpas(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "persistentvolumeclaim", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedPvcs(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "pod", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedPods(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "ingress", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedIngresses(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "poddisruptionbudget", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedPdbs(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "job", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedJobs(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "replicaset", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedReplicaSets(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "daemonset", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedDaemonSets(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "networkpolicy", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedNetworkPolicies(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "rolebinding", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedRoleBindings(clientset, namespace, clusterRoleNames, filterOpts, opts)
		}},
	}
}

// ClusterCollectors returns a collector for every supported built-in
// cluster-scoped resource.
func ClusterCollectors(clientset kubernetes.Interface, apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, filterOpts *filters.Options, opts common.Opts) []core.ClusterCollector {
	return []core.ClusterCollector{
		{Kind: "customresourcedefinition", Collect: func() core.ResourceDiff {
			return getUnusedCrds(apiExtClient, dynamicClient, filterOpts)
		}},
		{Kind: "persistentvolume", Collect: func() core.ResourceDiff {
			return getUnusedPvs(clientset, filterOpts)
		}},
		{Kind: "clusterrole", Collect: func() core.ResourceDiff {
			return getUnusedClusterRoles(clientset, filterOpts)
		}},
		{Kind: "clusterrolebinding", Collect: func() core.ResourceDiff {
			return getUnusedClusterRoleBindings(clientset, filterOpts, opts)
		}},
		{Kind: "storageclass", Collect: func() core.ResourceDiff {
			return getUnusedStorageClasses(clientset, filterOpts)
		}},
		{Kind: "volumeattachment", Collect: func() core.ResourceDiff {
			return getUnusedVolumeAttachments(clientset, filterOpts)
		}},
		{Kind: "priorityclass", Collect: func() core.ResourceDiff {
			return getUnusedPriorityClasses(clientset, filterOpts)
		}},
	}
}

func getUnusedCMs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	cmDiff, err := processNamespaceCM(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "configmaps", namespace, err)
	}
	namespaceCMDiff := core.ResourceDiff{
		ResourceType: "ConfigMap",
		Diff:         cmDiff,
	}
	return namespaceCMDiff
}

func getUnusedSVCs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	svcDiff, err := processNamespaceServices(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "services", namespace, err)
	}
	namespaceSVCDiff := core.ResourceDiff{
		ResourceType: "Service",
		Diff:         svcDiff,
	}
	return namespaceSVCDiff
}

func getUnusedSecrets(clientset kubernetes.Interface, namespace string, pvSecrets func() (map[string][]string, error), filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	var secretDiff []core.ResourceInfo
	refs, err := pvSecrets()
	if err == nil {
		secretDiff, err = processNamespaceSecret(clientset, namespace, refs[namespace], filterOpts, opts)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "secrets", namespace, err)
	}
	namespaceSecretDiff := core.ResourceDiff{
		ResourceType: "Secret",
		Diff:         secretDiff,
	}
	return namespaceSecretDiff
}

func getUnusedServiceAccounts(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	saDiff, err := processNamespaceSA(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "serviceaccounts", namespace, err)
	}
	namespaceSADiff := core.ResourceDiff{
		ResourceType: "ServiceAccount",
		Diff:         saDiff,
	}
	return namespaceSADiff
}

func getUnusedDeployments(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	deployDiff, err := processNamespaceDeployments(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "deployments", namespace, err)
	}
	namespaceSADiff := core.ResourceDiff{
		ResourceType: "Deployment",
		Diff:         deployDiff,
	}
	return namespaceSADiff
}

func getUnusedStatefulSets(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	stsDiff, err := processNamespaceStatefulSets(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "statefulSets", namespace, err)
	}
	namespaceSADiff := core.ResourceDiff{
		ResourceType: "StatefulSet",
		Diff:         stsDiff,
	}
	return namespaceSADiff
}

func getUnusedRoles(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	roleDiff, err := processNamespaceRoles(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "roles", namespace, err)
	}
	namespaceSADiff := core.ResourceDiff{
		ResourceType: "Role",
		Diff:         roleDiff,
	}
	return namespaceSADiff
}

func getUnusedClusterRoles(clientset kubernetes.Interface, filterOpts *filters.Options) core.ResourceDiff {
	clusterRoleDiff, err := processClusterRoles(clientset, filterOpts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s: %v\n", "clusterRoles", err)
	}
	aDiff := core.ResourceDiff{
		ResourceType: "ClusterRole",
		Diff:         clusterRoleDiff,
	}
	return aDiff
}

func getUnusedClusterRoleBindings(clientset kubernetes.Interface, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	clusterRoleBindingDiff, err := processClusterRoleBindings(clientset, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s: %v\n", "clusterRoleBindings", err)
	}
	aDiff := core.ResourceDiff{
		ResourceType: "ClusterRoleBinding",
		Diff:         clusterRoleBindingDiff,
	}
	return aDiff
}

func getUnusedHpas(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	hpaDiff, err := processNamespaceHpas(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "hpas", namespace, err)
	}
	namespaceHpaDiff := core.ResourceDiff{
		ResourceType: "Hpa",
		Diff:         hpaDiff,
	}
	return namespaceHpaDiff
}

func getUnusedPvcs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	pvcDiff, err := processNamespacePvcs(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "pvcs", namespace, err)
	}
	namespacePvcDiff := core.ResourceDiff{
		ResourceType: "Pvc",
		Diff:         pvcDiff,
	}
	return namespacePvcDiff
}

func getUnusedIngresses(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	ingressDiff, err := processNamespaceIngresses(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "ingresses", namespace, err)
	}
	namespaceIngressDiff := core.ResourceDiff{
		ResourceType: "Ingress",
		Diff:         ingressDiff,
	}
	return namespaceIngressDiff
}

func getUnusedPdbs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	pdbDiff, err := processNamespacePdbs(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "pdbs", namespace, err)
	}
	namespacePdbDiff := core.ResourceDiff{
		ResourceType: "Pdb",
		Diff:         pdbDiff,
	}
	return namespacePdbDiff
}

func getUnusedCrds(apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, filterOpts *filters.Options) core.ResourceDiff {
	crdDiff, err := processCrds(apiExtClient, dynamicClient, filterOpts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s: %v\n", "Crds", err)
	}
	allCrdDiff := core.ResourceDiff{
		ResourceType: "Crd",
		Diff:         crdDiff,
	}
	return allCrdDiff
}

func getUnusedPvs(clientset kubernetes.Interface, filterOpts *filters.Options) core.ResourceDiff {
	pvDiff, err := processPvs(clientset, filterOpts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s: %v\n", "Pvs", err)
	}
	allPvDiff := core.ResourceDiff{
		ResourceType: "Pv",
		Diff:         pvDiff,
	}
	return allPvDiff
}

func getUnusedPods(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	podDiff, err := processNamespacePods(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "pods", namespace, err)
	}
	namespacePodDiff := core.ResourceDiff{
		ResourceType: "Pod",
		Diff:         podDiff,
	}
	return namespacePodDiff
}

func getUnusedJobs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	jobDiff, err := processNamespaceJobs(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "jobs", namespace, err)
	}
	namespaceJobDiff := core.ResourceDiff{
		ResourceType: "Job",
		Diff:         jobDiff,
	}
	return namespaceJobDiff
}

func getUnusedReplicaSets(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	replicaSetDiff, err := processNamespaceReplicaSets(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "ReplicaSets", namespace, err)
	}
	namespaceRSDiff := core.ResourceDiff{
		ResourceType: "ReplicaSet",
		Diff:         replicaSetDiff,
	}
	return namespaceRSDiff
}

func getUnusedDaemonSets(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	dsDiff, err := processNamespaceDaemonSets(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "DaemonSets", namespace, err)
	}
	namespaceSADiff := core.ResourceDiff{
		ResourceType: "DaemonSet",
		Diff:         dsDiff,
	}
	return namespaceSADiff
}

func getUnusedStorageClasses(clientset kubernetes.Interface, filterOpts *filters.Options) core.ResourceDiff {
	scDiff, err := processStorageClasses(clientset, filterOpts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s: %v\n", "StorageClasses", err)
	}
	allScDiff := core.ResourceDiff{
		ResourceType: "StorageClass",
		Diff:         scDiff,
	}
	return allScDiff
}
func getUnusedVolumeAttachments(clientset kubernetes.Interface, filterOpts *filters.Options) core.ResourceDiff {
	vattsDiff, err := processVolumeAttachments(clientset, filterOpts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s: %v\n", "VolumeAttachments", err)
	}
	allVattsDiff := core.ResourceDiff{
		ResourceType: "VolumeAttachment",
		Diff:         vattsDiff,
	}
	return allVattsDiff
}

func getUnusedPriorityClasses(clientset kubernetes.Interface, filterOpts *filters.Options) core.ResourceDiff {
	pcDiff, err := processPriorityClasses(clientset, filterOpts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s: %v\n", "PriorityClasses", err)
	}
	allPcDiff := core.ResourceDiff{
		ResourceType: "PriorityClass",
		Diff:         pcDiff,
	}
	return allPcDiff
}

func getUnusedNetworkPolicies(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	netpolDiff, err := processNamespaceNetworkPolicies(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "NetworkPolicies", namespace, err)
	}
	namespaceNetpolDiff := core.ResourceDiff{
		ResourceType: "NetworkPolicy",
		Diff:         netpolDiff,
	}
	return namespaceNetpolDiff
}

func getUnusedRoleBindings(clientset kubernetes.Interface, namespace string, clusterRoleNames func() (sets.Set[string], error), filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	var roleBindingDiff []core.ResourceInfo
	names, err := clusterRoleNames()
	if err == nil {
		roleBindingDiff, err = processNamespaceRoleBindings(clientset, namespace, names, filterOpts, opts)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "RoleBindings", namespace, err)
	}

	namespaceRoleBindingDiff := core.ResourceDiff{
		ResourceType: "RoleBinding",
		Diff:         roleBindingDiff,
	}
	return namespaceRoleBindingDiff
}
