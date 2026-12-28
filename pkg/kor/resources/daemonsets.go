package resources

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

//go:embed exceptions/daemonsets/daemonsets.json
var daemonsetsConfig []byte

func processNamespaceDaemonSets(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]core.ResourceInfo, error) {
	daemonSetsList, err := clientset.AppsV1().DaemonSets(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	config, err := core.UnmarshalConfig(daemonsetsConfig)
	if err != nil {
		return nil, err
	}

	var daemonSetsWithoutReplicas []core.ResourceInfo

	for _, daemonSet := range daemonSetsList.Items {
		// Skip resources with ownerReferences if the general flag is set
		if filterOpts.IgnoreOwnerReferences && len(daemonSet.OwnerReferences) > 0 {
			continue
		}

		if pass, _ := core.Filter.SetObject(&daemonSet).Run(filterOpts); pass {
			continue
		}

		exceptionFound, err := core.IsResourceException(daemonSet.Name, daemonSet.Namespace, config.ExceptionDaemonSets)
		if err != nil {
			return nil, err
		}

		if exceptionFound {
			continue
		}

		if core.CheckFinalizers(daemonSet.Finalizers, daemonSet.DeletionTimestamp) {
			daemonSetsWithoutReplicas = append(daemonSetsWithoutReplicas, core.ResourceInfo{Name: daemonSet.Name, Reason: core.PendingDeletionReason})
			continue
		}

		if daemonSet.Labels["kor/used"] == "false" {
			reason := "Marked with unused label"
			daemonSetsWithoutReplicas = append(daemonSetsWithoutReplicas, core.ResourceInfo{Name: daemonSet.Name, Reason: reason})
			continue
		}

		if daemonSet.Status.CurrentNumberScheduled == 0 {
			reason := "DaemonSet has no replicas"
			daemonSetsWithoutReplicas = append(daemonSetsWithoutReplicas, core.ResourceInfo{Name: daemonSet.Name, Reason: reason})
		}
	}
	if opts.DeleteFlag {
		if daemonSetsWithoutReplicas, err = core.DeleteResource(filterOpts.RequestContext(), daemonSetsWithoutReplicas, clientset, namespace, "DaemonSet", opts.NoInteractive); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to delete DaemonSet %s in namespace %s: %v\n", daemonSetsWithoutReplicas, namespace, err)
		}
	}
	return daemonSetsWithoutReplicas, nil
}

func GetUnusedDaemonSets(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	resources := make(map[string]map[string][]core.ResourceInfo)
	for _, namespace := range filterOpts.Namespaces(clientset) {
		diff, err := processNamespaceDaemonSets(clientset, namespace, filterOpts, opts)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to process namespace %s: %v\n", namespace, err)
			continue
		}
		switch opts.GroupBy {
		case "namespace":
			resources[namespace] = make(map[string][]core.ResourceInfo)
			resources[namespace]["DaemonSet"] = diff
		case "resource":
			core.AppendResources(resources, "DaemonSet", namespace, diff)
		}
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

	unusedDaemonSets, err := core.UnusedResourceFormatter(outputFormat, outputBuffer, opts, jsonResponse)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}

	return unusedDaemonSets, nil
}
