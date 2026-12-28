package core

import (
	"fmt"
	"os"
)

// ResourceDiff holds the unused resources found for one resource type.
type ResourceDiff struct {
	ResourceType string
	Diff         []ResourceInfo
}

// NamespacedCollector finds the unused resources of one kind in a namespace.
type NamespacedCollector struct {
	// Kind is the lowercase singular resource name, as reported by discovery.
	Kind    string
	Collect func(namespace string) ResourceDiff
}

// ClusterCollector finds the unused resources of one cluster-scoped kind.
type ClusterCollector struct {
	// Kind is the lowercase singular resource name, as reported by discovery.
	Kind    string
	Collect func() ResourceDiff
}

func ResourceDiffJobPanicHandler(recovered any) {
	fmt.Fprintf(os.Stderr, "Failed to process resource diff job: %v\n", recovered)
}
