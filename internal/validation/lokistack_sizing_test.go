package validation_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	lokiv1 "github.com/grafana-community/loki-operator/api/loki/v1"
	"github.com/grafana-community/loki-operator/internal/validation"
)

func stackWithIngester(spec *lokiv1.LokiComponentSpec) *lokiv1.LokiStack {
	return &lokiv1.LokiStack{
		Spec: lokiv1.LokiStackSpec{
			Size: lokiv1.SizeOneXPico,
			Storage: lokiv1.ObjectStorageSpec{
				Schemas: []lokiv1.ObjectStorageSchema{
					{Version: lokiv1.ObjectStorageSchemaV13, EffectiveDate: "2024-10-22"},
				},
			},
			Template: &lokiv1.LokiTemplateSpec{Ingester: spec},
		},
	}
}

func TestLokiStackValidationWebhook_ComponentSizing(t *testing.T) {
	memory := func(value string) corev1.ResourceList {
		return corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(value)}
	}

	tt := []struct {
		desc    string
		spec    *lokiv1.LokiComponentSpec
		wantErr string
	}{
		{
			desc: "valid",
			spec: &lokiv1.LokiComponentSpec{
				Resources:      &lokiv1.ComponentResourcesSpec{Requests: memory("1Gi"), Limits: memory("1Gi")},
				StorageSize:    new(resource.MustParse("1Gi")),
				WALStorageSize: new(resource.MustParse("5Gi")),
			},
		},
		{
			desc: "request above limit",
			spec: &lokiv1.LokiComponentSpec{
				Resources: &lokiv1.ComponentResourcesSpec{Requests: memory("2Gi"), Limits: memory("1Gi")},
			},
			wantErr: "spec.template.ingester.resources.requests[memory]",
		},
		{
			desc:    "zero storage size",
			spec:    &lokiv1.LokiComponentSpec{StorageSize: new(resource.MustParse("0"))},
			wantErr: "spec.template.ingester.storageSize",
		},
		{
			desc:    "negative WAL storage size",
			spec:    &lokiv1.LokiComponentSpec{WALStorageSize: new(resource.MustParse("-1Gi"))},
			wantErr: "spec.template.ingester.walStorageSize",
		},
	}
	for _, tc := range tt {
		t.Run(tc.desc, func(t *testing.T) {
			v := &validation.LokiStackValidator{}
			_, err := v.ValidateCreate(context.Background(), stackWithIngester(tc.spec))
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func TestLokiStackValidationWebhook_StorageSizeUpdateWarning(t *testing.T) {
	withSize := func(size string) *lokiv1.LokiStack {
		return stackWithIngester(&lokiv1.LokiComponentSpec{WALStorageSize: new(resource.MustParse(size))})
	}

	tt := []struct {
		desc             string
		current, updated *lokiv1.LokiStack
		want             bool
	}{
		{"changed", withSize("5Gi"), withSize("10Gi"), true},
		{"added", stackWithIngester(nil), withSize("10Gi"), true},
		{"removed", withSize("10Gi"), stackWithIngester(nil), true},
		{"same value in another unit", withSize("1Gi"), withSize("1024Mi"), false},
		{"not set", stackWithIngester(nil), stackWithIngester(nil), false},
	}
	for _, tc := range tt {
		t.Run(tc.desc, func(t *testing.T) {
			v := &validation.LokiStackValidator{}
			warnings, err := v.ValidateUpdate(context.Background(), tc.current, tc.updated)
			require.NoError(t, err)
			if tc.want {
				require.Contains(t, warnings, lokiv1.WarnStorageSizeUpdate)
			} else {
				require.Empty(t, warnings)
			}
		})
	}
}
