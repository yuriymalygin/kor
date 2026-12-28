package resources

import (
	"bytes"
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

func processPvs(clientset kubernetes.Interface, filterOpts *filters.Options) ([]core.ResourceInfo, error) {
	pvs, err := clientset.CoreV1().PersistentVolumes().List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	var unusedPvs []core.ResourceInfo

	for _, pv := range pvs.Items {
		// Skip resources with ownerReferences if the general flag is set
		if filterOpts.IgnoreOwnerReferences && len(pv.OwnerReferences) > 0 {
			continue
		}

		if pass, _ := core.Filter.SetObject(&pv).Run(filterOpts); pass {
			continue
		}

		if core.CheckFinalizers(pv.Finalizers, pv.DeletionTimestamp) {
			unusedPvs = append(unusedPvs, core.ResourceInfo{Name: pv.Name, Reason: core.PendingDeletionReason})
			continue
		}

		if pv.Labels["kor/used"] == "false" {
			reason := "Marked with unused label"
			unusedPvs = append(unusedPvs, core.ResourceInfo{Name: pv.Name, Reason: reason})
			continue
		}

		if pv.Status.Phase != "Bound" {
			reason := "Persistent Volume is not in use"
			unusedPvs = append(unusedPvs, core.ResourceInfo{Name: pv.Name, Reason: reason})
		}

	}

	return unusedPvs, nil

}

func GetUnusedPvs(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	resources := make(map[string]map[string][]core.ResourceInfo)
	diff, err := processPvs(clientset, filterOpts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to process pvs: %v\n", err)
	}
	if opts.DeleteFlag {
		if diff, err = core.DeleteResource(filterOpts.RequestContext(), diff, clientset, "", "PV", opts.NoInteractive); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to delete PV %s: %v\n", diff, err)
		}
	}
	switch opts.GroupBy {
	case "namespace":
		resources[""] = make(map[string][]core.ResourceInfo)
		resources[""]["Pv"] = diff
	case "resource":
		core.AppendResources(resources, "Pv", "", diff)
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

	unusedPvs, err := core.UnusedResourceFormatter(outputFormat, outputBuffer, opts, jsonResponse)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}

	return unusedPvs, nil
}
