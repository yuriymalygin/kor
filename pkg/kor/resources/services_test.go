package resources

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/kubernetes/scheme"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/testutils"
)

func createTestServices(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testutils.TestNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testutils.TestNamespace, err)
	}

	endpoint1 := testutils.CreateTestEndpoint(testutils.TestNamespace, "test-endpoint1", 0, testutils.AppLabels)
	_, err = clientset.DiscoveryV1().EndpointSlices(testutils.TestNamespace).Create(context.TODO(), endpoint1, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating fake endpoint: %v", err)
	}

	endpoint2 := testutils.CreateTestEndpoint(testutils.TestNamespace, "test-endpoint2", 1, testutils.AppLabels)
	_, err = clientset.DiscoveryV1().EndpointSlices(testutils.TestNamespace).Create(context.TODO(), endpoint2, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake endpoint: %v", err)
	}

	endpoint3 := testutils.CreateTestEndpoint(testutils.TestNamespace, "test-endpoint3", 1, testutils.UsedLabels)
	_, err = clientset.DiscoveryV1().EndpointSlices(testutils.TestNamespace).Create(context.TODO(), endpoint3, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake endpoint: %v", err)
	}

	endpoint4 := testutils.CreateTestEndpoint(testutils.TestNamespace, "test-endpoint4", 1, testutils.UnusedLabels)
	_, err = clientset.DiscoveryV1().EndpointSlices(testutils.TestNamespace).Create(context.TODO(), endpoint4, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake endpoint: %v", err)
	}

	return clientset
}

func TestGetEndpointsWithoutSubsets(t *testing.T) {
	clientset := createTestServices(t)

	servicesWithoutEndpoints, err := processNamespaceServices(clientset, testutils.TestNamespace, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	if len(servicesWithoutEndpoints) != 2 {
		t.Errorf("Expected 2 service without endpoint, got %d", len(servicesWithoutEndpoints))
	}

	if servicesWithoutEndpoints[0].Name != "test-endpoint1" || servicesWithoutEndpoints[1].Name != "test-endpoint4" {
		t.Errorf("Expected 'test-endpoint1' and 'test-endpoint4', got %s, %s", servicesWithoutEndpoints[0], servicesWithoutEndpoints[1])
	}
}

func TestGetUnusedServicesStructured(t *testing.T) {
	clientset := createTestServices(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedServices(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedServicesStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		testutils.TestNamespace: {
			"Service": {
				"test-endpoint1",
				"test-endpoint4",
			},
		},
	}

	var actualOutput map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actualOutput); err != nil {
		t.Fatalf("Error unmarshaling actual output: %v", err)
	}

	if !reflect.DeepEqual(expectedOutput, actualOutput) {
		t.Errorf("Expected output does not match actual output")
	}
}

func TestFilterOwnerReferencedServices(t *testing.T) {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testutils.TestNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testutils.TestNamespace, err)
	}

	// Create two services - one owned by deployment, one standalone
	// Service owned by deployment
	ownedService := testutils.CreateTestService(testutils.TestNamespace, "owned-service")
	// Add owner reference to deployment
	ownedService.OwnerReferences = []v1.OwnerReference{
		{
			Kind: "Deployment",
			Name: "test-deployment",
		},
	}

	// Standalone Service
	standaloneService := testutils.CreateTestService(testutils.TestNamespace, "standalone-service")

	_, err = clientset.CoreV1().Services(testutils.TestNamespace).Create(context.TODO(), ownedService, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake service: %v", err)
	}

	_, err = clientset.CoreV1().Services(testutils.TestNamespace).Create(context.TODO(), standaloneService, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake service: %v", err)
	}

	// Create EndpointSlices for the services
	// EndpointSlice for owned service (with endpoints)
	ownedEndpointSlice := testutils.CreateTestEndpoint(testutils.TestNamespace, "owned-service-endpoints", 1, testutils.AppLabels)
	ownedEndpointSlice.Labels["kubernetes.io/service-name"] = "owned-service"
	ownedEndpointSlice.OwnerReferences = []v1.OwnerReference{
		{
			Kind: "Deployment",
			Name: "test-deployment",
		},
	}

	// EndpointSlice for standalone service (with endpoints)
	standaloneEndpointSlice := testutils.CreateTestEndpoint(testutils.TestNamespace, "standalone-service-endpoints", 1, testutils.AppLabels)
	standaloneEndpointSlice.Labels["kubernetes.io/service-name"] = "standalone-service"

	_, err = clientset.DiscoveryV1().EndpointSlices(testutils.TestNamespace).Create(context.TODO(), ownedEndpointSlice, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake endpoint slice: %v", err)
	}

	_, err = clientset.DiscoveryV1().EndpointSlices(testutils.TestNamespace).Create(context.TODO(), standaloneEndpointSlice, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake endpoint slice: %v", err)
	}

	// Test without filter - should return both
	filterOptsNoSkip := &filters.Options{IgnoreOwnerReferences: false}
	unusedWithoutFilter, err := processNamespaceServices(clientset, testutils.TestNamespace, filterOptsNoSkip, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused services: %v", err)
	}

	if len(unusedWithoutFilter) != 0 {
		t.Errorf("Expected 0 unused Service objects without filter (both have endpoints), got %d", len(unusedWithoutFilter))
	}

	// Create EndpointSlices without endpoints to make them unused
	// EndpointSlice for owned service (without endpoints)
	ownedEndpointSliceNoEndpoints := testutils.CreateTestEndpoint(testutils.TestNamespace, "owned-service-endpoints-empty", 0, testutils.AppLabels)
	ownedEndpointSliceNoEndpoints.Labels["kubernetes.io/service-name"] = "owned-service"
	ownedEndpointSliceNoEndpoints.OwnerReferences = []v1.OwnerReference{
		{
			Kind: "Deployment",
			Name: "test-deployment",
		},
	}

	// EndpointSlice for standalone service (without endpoints)
	standaloneEndpointSliceNoEndpoints := testutils.CreateTestEndpoint(testutils.TestNamespace, "standalone-service-endpoints-empty", 0, testutils.AppLabels)
	standaloneEndpointSliceNoEndpoints.Labels["kubernetes.io/service-name"] = "standalone-service"

	_, err = clientset.DiscoveryV1().EndpointSlices(testutils.TestNamespace).Create(context.TODO(), ownedEndpointSliceNoEndpoints, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake endpoint slice: %v", err)
	}

	_, err = clientset.DiscoveryV1().EndpointSlices(testutils.TestNamespace).Create(context.TODO(), standaloneEndpointSliceNoEndpoints, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake endpoint slice: %v", err)
	}

	// Test without filter - should return both
	unusedWithoutFilter2, err := processNamespaceServices(clientset, testutils.TestNamespace, filterOptsNoSkip, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused services: %v", err)
	}

	if len(unusedWithoutFilter2) != 2 {
		t.Errorf("Expected 2 unused Service objects without filter, got %d", len(unusedWithoutFilter2))
	}

	// Test with filter - should return only standalone
	filterOptsWithSkip := &filters.Options{IgnoreOwnerReferences: true}
	unusedWithFilter, err := processNamespaceServices(clientset, testutils.TestNamespace, filterOptsWithSkip, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused services: %v", err)
	}

	if len(unusedWithFilter) != 1 {
		t.Errorf("Expected 1 unused Service object with filter, got %d", len(unusedWithFilter))
	}

	if unusedWithFilter[0].Name != "standalone-service" {
		t.Errorf("Expected standalone-service to be unused, got %s", unusedWithFilter[0].Name)
	}
}

func createTestServiceObject(t *testing.T, clientset *fake.Clientset, service *corev1.Service) {
	t.Helper()
	if _, err := clientset.CoreV1().Services(testutils.TestNamespace).Create(context.TODO(), service, v1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating fake service: %v", err)
	}
}

func TestProcessNamespaceServicesPendingDeletion(t *testing.T) {
	stuckInfo := func(name string) core.ResourceInfo {
		return core.ResourceInfo{Name: name, Reason: core.PendingDeletionReason}
	}

	tests := []struct {
		name       string
		filterOpts *filters.Options
		setup      func(t *testing.T, clientset *fake.Clientset)
		expected   []core.ResourceInfo
	}{
		{
			name:       "stuck service with endpoints is reported with the finalizer reason",
			filterOpts: &filters.Options{},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				createTestServiceObject(t, clientset, testutils.CreateTestPendingDeletionService("stuck-svc", map[string]string{}))
				testutils.CreateTestServiceEndpoints(t, clientset, "stuck-svc", 1)
			},
			expected: []core.ResourceInfo{stuckInfo("stuck-svc")},
		},
		{
			name:       "stuck service without an endpointslice object is reported",
			filterOpts: &filters.Options{},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				createTestServiceObject(t, clientset, testutils.CreateTestPendingDeletionService("stuck-svc", map[string]string{}))
			},
			expected: []core.ResourceInfo{stuckInfo("stuck-svc")},
		},
		{
			name:       "stuck service without endpoints is reported once",
			filterOpts: &filters.Options{},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				createTestServiceObject(t, clientset, testutils.CreateTestPendingDeletionService("stuck-svc", map[string]string{}))
				testutils.CreateTestServiceEndpoints(t, clientset, "stuck-svc", 0)
			},
			expected: []core.ResourceInfo{stuckInfo("stuck-svc")},
		},
		{
			name:       "stuck service marked unused is reported once with the finalizer reason",
			filterOpts: &filters.Options{},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				createTestServiceObject(t, clientset, testutils.CreateTestPendingDeletionService("stuck-svc", map[string]string{"kor/used": "false"}))
				testutils.CreateTestServiceEndpoints(t, clientset, "stuck-svc", 1)
			},
			expected: []core.ResourceInfo{stuckInfo("stuck-svc")},
		},
		{
			name:       "service with a deletion timestamp but no finalizers is not reported as stuck",
			filterOpts: &filters.Options{},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				service := testutils.CreateTestPendingDeletionService("svc", map[string]string{})
				service.Finalizers = nil
				createTestServiceObject(t, clientset, service)
				testutils.CreateTestServiceEndpoints(t, clientset, "svc", 1)
			},
			expected: nil,
		},
		{
			name:       "unused service keeps its reason next to a stuck one",
			filterOpts: &filters.Options{},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				createTestServiceObject(t, clientset, testutils.CreateTestPendingDeletionService("stuck-svc", map[string]string{}))
				testutils.CreateTestServiceEndpoints(t, clientset, "stuck-svc", 0)
				createTestServiceObject(t, clientset, testutils.CreateTestService(testutils.TestNamespace, "empty-svc"))
				testutils.CreateTestServiceEndpoints(t, clientset, "empty-svc", 0)
				createTestServiceObject(t, clientset, testutils.CreateTestService(testutils.TestNamespace, "used-svc"))
				testutils.CreateTestServiceEndpoints(t, clientset, "used-svc", 1)
			},
			expected: []core.ResourceInfo{stuckInfo("stuck-svc"), {Name: "empty-svc", Reason: "Service has no endpointslices"}},
		},
		{
			name:       "owner references are skipped when ignoring them",
			filterOpts: &filters.Options{IgnoreOwnerReferences: true},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				service := testutils.CreateTestPendingDeletionService("stuck-svc", map[string]string{})
				service.OwnerReferences = []v1.OwnerReference{{Kind: "Deployment", Name: "test-deployment"}}
				createTestServiceObject(t, clientset, service)
				testutils.CreateTestServiceEndpoints(t, clientset, "stuck-svc", 1)
			},
			expected: nil,
		},
		{
			name:       "kor/used=true is skipped",
			filterOpts: &filters.Options{},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				createTestServiceObject(t, clientset, testutils.CreateTestPendingDeletionService("stuck-svc", map[string]string{"kor/used": "true"}))
				testutils.CreateTestServiceEndpoints(t, clientset, "stuck-svc", 1)
			},
			expected: nil,
		},
		{
			name:       "excluded labels are skipped",
			filterOpts: &filters.Options{ExcludeLabels: []string{"team=a"}},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				createTestServiceObject(t, clientset, testutils.CreateTestPendingDeletionService("stuck-svc", map[string]string{"team": "a"}))
				createTestServiceObject(t, clientset, testutils.CreateTestPendingDeletionService("other-svc", map[string]string{"team": "b"}))
			},
			expected: []core.ResourceInfo{stuckInfo("other-svc")},
		},
		{
			name:       "only included labels are listed",
			filterOpts: &filters.Options{IncludeLabels: "team=a"},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				createTestServiceObject(t, clientset, testutils.CreateTestPendingDeletionService("stuck-svc", map[string]string{"team": "a"}))
				createTestServiceObject(t, clientset, testutils.CreateTestPendingDeletionService("other-svc", map[string]string{"team": "b"}))
			},
			expected: []core.ResourceInfo{stuckInfo("stuck-svc")},
		},
		{
			name:       "services newer than the age filter allows are skipped",
			filterOpts: &filters.Options{OlderThan: "1h"},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				service := testutils.CreateTestPendingDeletionService("stuck-svc", map[string]string{})
				service.CreationTimestamp = v1.Time{Time: time.Now()}
				createTestServiceObject(t, clientset, service)
				testutils.CreateTestServiceEndpoints(t, clientset, "stuck-svc", 1)
			},
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clientset := fake.NewClientset()
			tt.setup(t, clientset)

			result, err := processNamespaceServices(clientset, testutils.TestNamespace, tt.filterOpts, common.Opts{})
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}

			if !slices.Equal(result, tt.expected) {
				t.Errorf("Expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func init() {
	scheme.Scheme = runtime.NewScheme()
	_ = appsv1.AddToScheme(scheme.Scheme)
}
