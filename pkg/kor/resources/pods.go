package resources

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

func processNamespacePods(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]core.ResourceInfo, error) {
	podsList, err := clientset.CoreV1().Pods(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	var evictedPods []core.ResourceInfo

	for _, pod := range podsList.Items {
		// Skip resources with ownerReferences if the general flag is set
		if filterOpts.IgnoreOwnerReferences && len(pod.OwnerReferences) > 0 {
			continue
		}

		if pass, _ := core.Filter.SetObject(&pod).Run(filterOpts); pass {
			continue
		}

		if core.CheckFinalizers(pod.Finalizers, pod.DeletionTimestamp) {
			evictedPods = append(evictedPods, core.ResourceInfo{Name: pod.Name, Reason: core.PendingDeletionReason})
			continue
		}

		if pod.Labels["kor/used"] == "false" {
			reason := "Marked with unused label"
			evictedPods = append(evictedPods, core.ResourceInfo{Name: pod.Name, Reason: reason})
			continue
		}

		if pod.Status.Phase == corev1.PodFailed && pod.Status.Reason == "Evicted" {
			reason := "Pod is evicted"
			evictedPods = append(evictedPods, core.ResourceInfo{Name: pod.Name, Reason: reason})
		}

		if pod.Status.Phase == corev1.PodFailed && pod.Status.Reason == "CrashLoopBackOff" {
			reason := "Pod is in CrashLoopBackOff"
			evictedPods = append(evictedPods, core.ResourceInfo{Name: pod.Name, Reason: reason})
		}

	}
	if opts.DeleteFlag {
		if evictedPods, err = core.DeleteResource(filterOpts.RequestContext(), evictedPods, clientset, namespace, "Pod", opts.NoInteractive); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to delete Pod %s in namespace %s: %v\n", evictedPods, namespace, err)
		}
	}

	return evictedPods, nil
}

func GetUnusedPods(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	resources := make(map[string]map[string][]core.ResourceInfo)
	for _, namespace := range filterOpts.Namespaces(clientset) {
		diff, err := processNamespacePods(clientset, namespace, filterOpts, opts)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to process namespace %s: %v\n", namespace, err)
			continue
		}
		switch opts.GroupBy {
		case "namespace":
			resources[namespace] = make(map[string][]core.ResourceInfo)
			resources[namespace]["Pod"] = diff
		case "resource":
			core.AppendResources(resources, "Pod", namespace, diff)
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

	unusedPods, err := core.UnusedResourceFormatter(outputFormat, outputBuffer, opts, jsonResponse)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}

	return unusedPods, nil
}
