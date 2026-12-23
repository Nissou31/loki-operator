package manifests

import (
	"testing"

	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"sigs.k8s.io/controller-runtime/pkg/client"

	lokiv1 "github.com/grafana-community/loki-operator/api/loki/v1"
)

func resourceList(cpu, memory string) corev1.ResourceList {
	list := corev1.ResourceList{}
	if cpu != "" {
		list[corev1.ResourceCPU] = resource.MustParse(cpu)
	}
	if memory != "" {
		list[corev1.ResourceMemory] = resource.MustParse(memory)
	}
	return list
}

func requireResources(t *testing.T, want, got corev1.ResourceList) {
	t.Helper()
	require.Len(t, got, len(want))
	for name, quantity := range want {
		gotQuantity := got[name]
		require.Zero(t, quantity.Cmp(gotQuantity), "%s: want %s, got %s", name, quantity.String(), gotQuantity.String())
	}
}

func TestApplyDefaultSettings_ComponentResources(t *testing.T) {
	// The 1x.pico ingester requests 500m CPU and 3Gi memory, 1x.demo has no requests.
	tt := []struct {
		desc                string
		size                lokiv1.LokiStackSizeType
		useRequestsAsLimits bool
		resources           *lokiv1.ComponentResourcesSpec
		wantRequests        corev1.ResourceList
		wantLimits          corev1.ResourceList
	}{
		{
			desc:         "no override keeps the size",
			size:         lokiv1.SizeOneXPico,
			wantRequests: resourceList("500m", "3Gi"),
		},
		{
			desc:         "partial request keeps other resources of the size",
			size:         lokiv1.SizeOneXPico,
			resources:    &lokiv1.ComponentResourcesSpec{Requests: resourceList("", "1Gi")},
			wantRequests: resourceList("500m", "1Gi"),
		},
		{
			desc:         "limit below the size request lowers the request",
			size:         lokiv1.SizeOneXPico,
			resources:    &lokiv1.ComponentResourcesSpec{Limits: resourceList("", "1Gi")},
			wantRequests: resourceList("500m", "1Gi"),
			wantLimits:   resourceList("", "1Gi"),
		},
		{
			desc:         "limit above the size request keeps the request",
			size:         lokiv1.SizeOneXPico,
			resources:    &lokiv1.ComponentResourcesSpec{Limits: resourceList("", "4Gi")},
			wantRequests: resourceList("500m", "3Gi"),
			wantLimits:   resourceList("", "4Gi"),
		},
		{
			desc:                "requests as limits uses custom requests and keeps explicit limits",
			size:                lokiv1.SizeOneXPico,
			useRequestsAsLimits: true,
			resources: &lokiv1.ComponentResourcesSpec{
				Requests: resourceList("250m", "1Gi"),
				Limits:   resourceList("", "2Gi"),
			},
			wantRequests: resourceList("250m", "1Gi"),
			wantLimits:   resourceList("250m", "2Gi"),
		},
		{
			desc:         "size without requests",
			size:         lokiv1.SizeOneXDemo,
			resources:    &lokiv1.ComponentResourcesSpec{Requests: resourceList("100m", ""), Limits: resourceList("", "1Gi")},
			wantRequests: resourceList("100m", "1Gi"),
			wantLimits:   resourceList("", "1Gi"),
		},
	}
	for _, tc := range tt {
		t.Run(tc.desc, func(t *testing.T) {
			opts := Options{
				Stack: lokiv1.LokiStackSpec{
					Size: tc.size,
					Template: &lokiv1.LokiTemplateSpec{
						UseRequestsAsLimits: tc.useRequestsAsLimits,
						Ingester:            &lokiv1.LokiComponentSpec{Resources: tc.resources},
					},
				},
			}
			require.NoError(t, ApplyDefaultSettings(&opts))

			requireResources(t, tc.wantRequests, opts.ResourceRequirements.Ingester.Requests)
			requireResources(t, tc.wantLimits, opts.ResourceRequirements.Ingester.Limits)

			// The size table must not be changed by overrides of a single stack.
			defaults := Options{Stack: lokiv1.LokiStackSpec{Size: lokiv1.SizeOneXPico}}
			require.NoError(t, ApplyDefaultSettings(&defaults))
			requireResources(t, resourceList("500m", "3Gi"), defaults.ResourceRequirements.Ingester.Requests)
		})
	}
}

func TestBuildAll_ComponentSizing(t *testing.T) {
	component := func(cpu, storage, wal string) *lokiv1.LokiComponentSpec {
		spec := &lokiv1.LokiComponentSpec{
			Resources: &lokiv1.ComponentResourcesSpec{Requests: resourceList(cpu, "")},
		}
		if storage != "" {
			spec.StorageSize = new(resource.MustParse(storage))
		}
		if wal != "" {
			spec.WALStorageSize = new(resource.MustParse(wal))
		}
		return spec
	}

	opts := Options{
		Name:      "test",
		Namespace: "test",
		Stack: lokiv1.LokiStackSpec{
			Size:  lokiv1.SizeOneXPico,
			Rules: &lokiv1.RulesSpec{Enabled: true},
			Template: &lokiv1.LokiTemplateSpec{
				Compactor:     component("11m", "1Gi", ""),
				Distributor:   component("12m", "", ""),
				Ingester:      component("13m", "2Gi", "3Gi"),
				Querier:       component("14m", "", ""),
				QueryFrontend: component("15m", "", ""),
				Gateway:       component("16m", "", ""),
				IndexGateway:  component("17m", "4Gi", ""),
				Ruler:         component("18m", "5Gi", "6Gi"),
			},
		},
		Timeouts: defaultTimeoutConfig,
	}
	opts.Gates.LokiStackGateway = true
	opts.Stack.Tenants = &lokiv1.TenantsSpec{Mode: lokiv1.Passthrough}
	require.NoError(t, ApplyDefaultSettings(&opts))

	objs, err := BuildAll(opts)
	require.NoError(t, err)

	wantCPU := map[string]string{
		CompactorName("test"):     "11m",
		DistributorName("test"):   "12m",
		IngesterName("test"):      "13m",
		QuerierName("test"):       "14m",
		QueryFrontendName("test"): "15m",
		GatewayName("test"):       "16m",
		IndexGatewayName("test"):  "17m",
		RulerName("test"):         "18m",
	}
	wantVolumes := map[string][]string{
		CompactorName("test"):    {"1Gi"},
		IngesterName("test"):     {"2Gi", "3Gi"},
		IndexGatewayName("test"): {"4Gi"},
		RulerName("test"):        {"5Gi", "6Gi"},
	}

	gotCPU := map[string]string{}
	gotVolumes := map[string][]string{}
	collect := func(obj client.Object, pod corev1.PodSpec) {
		gotCPU[obj.GetName()] = pod.Containers[0].Resources.Requests.Cpu().String()
	}
	for _, obj := range objs {
		switch o := obj.(type) {
		case *appsv1.Deployment:
			collect(o, o.Spec.Template.Spec)
		case *appsv1.StatefulSet:
			collect(o, o.Spec.Template.Spec)
			for _, pvc := range o.Spec.VolumeClaimTemplates {
				gotVolumes[o.Name] = append(gotVolumes[o.Name], pvc.Spec.Resources.Requests.Storage().String())
			}
		}
	}
	require.Equal(t, wantCPU, gotCPU)
	require.Equal(t, wantVolumes, gotVolumes)
}
