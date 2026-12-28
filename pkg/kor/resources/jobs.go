package resources

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"slices"

	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

//go:embed exceptions/jobs/jobs.json
var jobsConfig []byte

func processNamespaceJobs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]core.ResourceInfo, error) {
	jobsList, err := clientset.BatchV1().Jobs(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	config, err := core.UnmarshalConfig(jobsConfig)
	if err != nil {
		return nil, err
	}

	var unusedJobNames []core.ResourceInfo

	for _, job := range jobsList.Items {
		if pass, _ := core.Filter.SetObject(&job).Run(filterOpts); pass {
			continue
		}

		if core.CheckFinalizers(job.Finalizers, job.DeletionTimestamp) {
			unusedJobNames = append(unusedJobNames, core.ResourceInfo{Name: job.Name, Reason: core.PendingDeletionReason})
			continue
		}

		if job.Labels["kor/used"] == "false" {
			reason := "Marked with unused label"
			unusedJobNames = append(unusedJobNames, core.ResourceInfo{Name: job.Name, Reason: reason})
			continue
		}

		// Skip resources with ownerReferences if the general flag is set
		if filterOpts.IgnoreOwnerReferences && len(job.OwnerReferences) > 0 {
			continue
		}

		exceptionFound, err := core.IsResourceException(job.Name, job.Namespace, config.ExceptionJobs)
		if err != nil {
			return nil, err
		}

		if exceptionFound {
			continue
		}

		// if the job has completionTime and succeeded count greater than zero, think the job is completed
		if job.Status.CompletionTime != nil && job.Status.Succeeded > 0 {
			reason := "Job has completed"
			unusedJobNames = append(unusedJobNames, core.ResourceInfo{Name: job.Name, Reason: reason})
			continue
		} else {
			failureReasons := []string{"BackoffLimitExceeded", "DeadlineExceeded", "FailedIndexes"}

			// Check if the job has a condition indicating it has failed
			for _, condition := range job.Status.Conditions {
				if condition.Type == batchv1.JobFailed && slices.Contains(failureReasons, condition.Reason) {
					unusedJobNames = append(unusedJobNames, core.ResourceInfo{Name: job.Name, Reason: condition.Message})
					break
				}
				if condition.Type == batchv1.JobSuspended {
					unusedJobNames = append(unusedJobNames, core.ResourceInfo{Name: job.Name, Reason: condition.Message})
					break
				}
			}
		}
	}

	if opts.DeleteFlag {
		if unusedJobNames, err = core.DeleteResource(filterOpts.RequestContext(), unusedJobNames, clientset, namespace, "Job", opts.NoInteractive); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to delete Job %s in namespace %s: %v\n", unusedJobNames, namespace, err)
		}
	}

	return unusedJobNames, nil
}

func GetUnusedJobs(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	resources := make(map[string]map[string][]core.ResourceInfo)
	for _, namespace := range filterOpts.Namespaces(clientset) {
		diff, err := processNamespaceJobs(clientset, namespace, filterOpts, opts)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to process namespace %s: %v\n", namespace, err)
			continue
		}
		switch opts.GroupBy {
		case "namespace":
			resources[namespace] = make(map[string][]core.ResourceInfo)
			resources[namespace]["Job"] = diff
		case "resource":
			core.AppendResources(resources, "Job", namespace, diff)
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

	unusedJobs, err := core.UnusedResourceFormatter(outputFormat, outputBuffer, opts, jsonResponse)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}

	return unusedJobs, nil
}
