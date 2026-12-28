package resources

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

//go:embed exceptions/storageclasses/storageclasses.json
var storageClassesConfig []byte

func retrieveUsedStorageClasses(ctx context.Context, clientset kubernetes.Interface) ([]string, error) {
	pvs, err := clientset.CoreV1().PersistentVolumes().List(ctx, metav1.ListOptions{})
	if err != nil {
		fmt.Printf("Failed to list PVs: %v\n", err)
		os.Exit(1)
	}

	pvcs, err := clientset.CoreV1().PersistentVolumeClaims("").List(ctx, metav1.ListOptions{})
	if err != nil {
		fmt.Printf("Failed to list PVCs: %v\n", err)
		os.Exit(1)
	}

	var usedStorageClasses []string

	// Iterate through each PV and check for StorageClass usage
	for _, pv := range pvs.Items {
		if pv.Spec.StorageClassName != "" {
			usedStorageClasses = append(usedStorageClasses, pv.Spec.StorageClassName)
		}
	}

	// Iterate through each PVC and check for StorageClass usage
	for _, pvc := range pvcs.Items {
		if pvc.Spec.StorageClassName != nil {
			usedStorageClasses = append(usedStorageClasses, *pvc.Spec.StorageClassName)
		}
	}

	return usedStorageClasses, err
}

func processStorageClasses(clientset kubernetes.Interface, filterOpts *filters.Options) ([]core.ResourceInfo, error) {
	scs, err := clientset.StorageV1().StorageClasses().List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	config, err := core.UnmarshalConfig(storageClassesConfig)
	if err != nil {
		return nil, err
	}

	var unusedStorageClasses []core.ResourceInfo
	storageClassNames := make([]string, 0, len(scs.Items))

	for _, sc := range scs.Items {
		// Skip resources with ownerReferences if the general flag is set
		if filterOpts.IgnoreOwnerReferences && len(sc.OwnerReferences) > 0 {
			continue
		}

		if pass, _ := core.Filter.SetObject(&sc).Run(filterOpts); pass {
			continue
		}

		if core.CheckFinalizers(sc.Finalizers, sc.DeletionTimestamp) {
			unusedStorageClasses = append(unusedStorageClasses, core.ResourceInfo{Name: sc.Name, Reason: core.PendingDeletionReason})
			continue
		}

		if sc.Labels["kor/used"] == "false" {
			unusedStorageClasses = append(unusedStorageClasses, core.ResourceInfo{Name: sc.Name, Reason: "Marked with unused label"})
			continue
		}

		exceptionFound, err := core.IsResourceException(sc.Name, sc.Namespace, config.ExceptionStorageClasses)
		if err != nil {
			return nil, err
		}

		if exceptionFound {
			continue
		}

		storageClassNames = append(storageClassNames, sc.Name)
	}

	usedStorageClasses, err := retrieveUsedStorageClasses(filterOpts.RequestContext(), clientset)
	if err != nil {
		return nil, err
	}

	diff := core.CalculateResourceDifference(usedStorageClasses, storageClassNames)
	for _, name := range diff {
		unusedStorageClasses = append(unusedStorageClasses, core.ResourceInfo{Name: name, Reason: "Not in Use"})
	}
	return unusedStorageClasses, nil
}

func GetUnusedStorageClasses(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	resources := make(map[string]map[string][]core.ResourceInfo)
	diff, err := processStorageClasses(clientset, filterOpts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to process storageClasses: %v\n", err)
	}
	if opts.DeleteFlag {
		if diff, err = core.DeleteResource(filterOpts.RequestContext(), diff, clientset, "", "StorageClass", opts.NoInteractive); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to delete StorageClass %s: %v\n", diff, err)
		}
	}
	switch opts.GroupBy {
	case "namespace":
		resources[""] = make(map[string][]core.ResourceInfo)
		resources[""]["StorageClass"] = diff
	case "resource":
		core.AppendResources(resources, "StorageClass", "", diff)
	}

	var outputBuffer bytes.Buffer
	var jsonResponse []byte
	switch outputFormat {
	case "table":
		outputBuffer = core.FormatOutput(resources, opts)
	case "json", "yaml":
		var err error
		if jsonResponse, err = json.MarshalIndent(resources, "", "  "); err != nil {
			return "", err
		}
	}

	unusedStorageClasses, err := core.UnusedResourceFormatter(outputFormat, outputBuffer, opts, jsonResponse)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}

	return unusedStorageClasses, nil
}
