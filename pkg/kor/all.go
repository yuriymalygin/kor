package kor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"

	apiextensionsclientset "k8s.io/apiextensions-api/pkg/client/clientset/clientset"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kor/crds"
	"github.com/yonahd/kor/pkg/kor/resources"
	"github.com/yonahd/kor/pkg/utils"
)

var NamespacedFlagUsed bool

type GetUnusedResourceJSONResponse struct {
	ResourceType string              `json:"resourceType"`
	Namespaces   map[string][]string `json:"namespaces"`
}

// namespacedCollectors returns the collectors of all namespaced resources, with
// the custom resources only when includeCRDs is set.
func namespacedCollectors(clientset kubernetes.Interface, dynamicClient dynamic.Interface, filterOpts *filters.Options, opts common.Opts, includeCRDs bool) []core.NamespacedCollector {
	collectors := resources.NamespacedCollectors(clientset, filterOpts, opts)
	if includeCRDs {
		collectors = append(collectors, crds.NamespacedCollectors(clientset, dynamicClient, filterOpts, opts)...)
	}
	return collectors
}

// deleteDiff deletes the resources in diff and returns the entries to show in
// their place. It reports false, with the entries unchanged, for types that
// cannot be deleted.
func deleteDiff(ctx context.Context, clientset kubernetes.Interface, dynamicClient dynamic.Interface, diff core.ResourceDiff, namespace string, noInteractive bool) ([]core.ResourceInfo, bool, error) {
	if crds.IsDeletable(diff.ResourceType) {
		deleted, err := crds.DeleteResource(ctx, diff.Diff, dynamicClient, namespace, diff.ResourceType, noInteractive)
		return deleted, true, err
	}
	deleteType, deletable := core.DeleteResourceType(ctx, diff.ResourceType)
	if !deletable {
		return diff.Diff, false, nil
	}
	deleted, err := core.DeleteResource(ctx, diff.Diff, clientset, namespace, deleteType, noInteractive)
	return deleted, true, err
}

func GetUnusedAllNamespaced(filterOpts *filters.Options, clientset kubernetes.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts) (string, error) {
	resources := make(map[string]map[string][]core.ResourceInfo)
	maxWorkers := utils.MaxParallelWorkers()
	namespaces := filterOpts.Namespaces(clientset)
	collectors := namespacedCollectors(clientset, dynamicClient, filterOpts, opts, opts.IncludeCRDs)

	type namespaceResult struct {
		namespace string
		diffs     []core.ResourceDiff
	}

	namespaceJobs := make([]func() namespaceResult, 0, len(namespaces))
	for _, namespace := range namespaces {
		ns := namespace
		namespaceJobs = append(namespaceJobs, func() namespaceResult {
			jobs := make([]func() core.ResourceDiff, 0, len(collectors))
			for _, collector := range collectors {
				jobs = append(jobs, func() core.ResourceDiff { return collector.Collect(ns) })
			}
			resourceDiffs := utils.RunJobs(jobs, maxWorkers, core.ResourceDiffJobPanicHandler)

			return namespaceResult{namespace: ns, diffs: resourceDiffs}
		})
	}

	namespaceResults := utils.RunJobs(namespaceJobs, maxWorkers, core.ResourceDiffJobPanicHandler)
	for _, result := range namespaceResults {
		switch opts.GroupBy {
		case "namespace":
			resources[result.namespace] = make(map[string][]core.ResourceInfo)
			for _, diff := range result.diffs {
				resources[result.namespace][diff.ResourceType] = diff.Diff
			}
		case "resource":
			for _, diff := range result.diffs {
				core.AppendResources(resources, diff.ResourceType, result.namespace, diff.Diff)
			}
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

	unusedAllNamespaced, err := core.UnusedResourceFormatter(outputFormat, outputBuffer, opts, jsonResponse)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}

	return unusedAllNamespaced, nil
}

func GetUnusedAllNonNamespaced(filterOpts *filters.Options, clientset kubernetes.Interface, apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts) (string, error) {
	unusedResources := make(map[string]map[string][]core.ResourceInfo)

	// The results are deleted one kind at a time below, so keep the collectors
	// from deleting on their own.
	collectOpts := opts
	collectOpts.DeleteFlag = false

	collectors := resources.ClusterCollectors(clientset, apiExtClient, dynamicClient, filterOpts, collectOpts)
	jobs := make([]func() core.ResourceDiff, 0, len(collectors))
	for _, collector := range collectors {
		jobs = append(jobs, collector.Collect)
	}
	resourceDiffs := utils.RunJobs(jobs, utils.MaxParallelWorkers(), core.ResourceDiffJobPanicHandler)
	if opts.DeleteFlag {
		for i, diff := range resourceDiffs {
			if len(diff.Diff) == 0 {
				continue
			}
			deletedDiff, deletable, err := deleteDiff(filterOpts.RequestContext(), clientset, dynamicClient, diff, "", opts.NoInteractive)
			if !deletable {
				fmt.Fprintf(os.Stderr, "Deleting %s is not supported, leaving the entries as reported\n", diff.ResourceType)
				continue
			}
			resourceDiffs[i].Diff = deletedDiff
			if err != nil {
				fmt.Fprintf(os.Stderr, "Failed to delete %s %s: %v\n", diff.ResourceType, deletedDiff, err)
			}
		}
	}
	switch opts.GroupBy {
	case "namespace":
		unusedResources[""] = make(map[string][]core.ResourceInfo)
		for _, diff := range resourceDiffs {
			unusedResources[""][diff.ResourceType] = diff.Diff
		}
	case "resource":
		for _, diff := range resourceDiffs {
			core.AppendResources(unusedResources, diff.ResourceType, "", diff.Diff)
		}

	}

	var outputBuffer bytes.Buffer
	var jsonResponse []byte
	switch outputFormat {
	case "table":
		outputBuffer = core.FormatOutput(unusedResources, opts)
	case "json", "yaml":
		var err error
		if jsonResponse, err = json.MarshalIndent(unusedResources, "", "  "); err != nil {
			return "", err
		}
	}

	unusedAllNonNamespaced, err := core.UnusedResourceFormatter(outputFormat, outputBuffer, opts, jsonResponse)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}

	return unusedAllNonNamespaced, nil
}

func GetUnusedAll(filterOpts *filters.Options, clientset kubernetes.Interface, apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts) (string, error) {
	if NamespacedFlagUsed {
		if opts.Namespaced {
			return GetUnusedAllNamespaced(filterOpts, clientset, dynamicClient, outputFormat, opts)
		}
		return GetUnusedAllNonNamespaced(filterOpts, clientset, apiExtClient, dynamicClient, outputFormat, opts)
	}

	unusedAllNamespaced, err := GetUnusedAllNamespaced(filterOpts, clientset, dynamicClient, outputFormat, opts)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}

	// Skip getting non-namespaced resources if --include-namespaces flag is used
	if len(filterOpts.IncludeNamespaces) > 0 {
		return unusedAllNamespaced, nil
	}

	unusedAllNonNamespaced, err := GetUnusedAllNonNamespaced(filterOpts, clientset, apiExtClient, dynamicClient, outputFormat, opts)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}

	unusedAll := make(map[string]interface{})

	if outputFormat != "json" {
		unusedAll := unusedAllNamespaced + unusedAllNonNamespaced

		return unusedAll, nil
	} else {
		var namespacedResourceMap, nonNamespacedResourceMap map[string]interface{}

		if err := json.Unmarshal([]byte(unusedAllNamespaced), &namespacedResourceMap); err != nil {
			return "", err
		}
		if err := json.Unmarshal([]byte(unusedAllNonNamespaced), &nonNamespacedResourceMap); err != nil {
			return "", err
		}

		for k, v := range namespacedResourceMap {
			unusedAll[k] = v
		}
		for k, v := range nonNamespacedResourceMap {
			unusedAll[k] = v
		}

		jsonResponse, err := json.MarshalIndent(unusedAll, "", "  ")
		if err != nil {
			return "", err
		}

		return string(jsonResponse), nil
	}
}

func SetNamespacedFlagState(isFlagUsed bool) {
	NamespacedFlagUsed = isFlagUsed
}
