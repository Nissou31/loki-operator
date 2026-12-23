package manifests

import (
	"testing"

	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"

	lokiv1 "github.com/grafana-community/loki-operator/api/loki/v1"
)

func TestBuildAll_VolumePermissions(t *testing.T) {
	for _, tc := range []struct {
		desc       string
		openShift  bool
		restricted bool
	}{
		{desc: "kubernetes"},
		{desc: "kubernetes with restricted pod security", restricted: true},
		{desc: "openshift", openShift: true, restricted: true},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			opts := Options{
				Name:      "test",
				Namespace: "test",
				Stack: lokiv1.LokiStackSpec{
					Size:  lokiv1.SizeOneXDemo,
					Rules: &lokiv1.RulesSpec{Enabled: true},
				},
				Timeouts: defaultTimeoutConfig,
			}
			opts.Gates.OpenShift.Enabled = tc.openShift
			opts.Gates.RestrictedPodSecurityStandard = tc.restricted
			require.NoError(t, ApplyDefaultSettings(&opts))

			objs, err := BuildAll(opts)
			require.NoError(t, err)

			statefulSets := 0
			for _, obj := range objs {
				sts, ok := obj.(*appsv1.StatefulSet)
				if !ok {
					continue
				}
				statefulSets++

				securityContext := sts.Spec.Template.Spec.SecurityContext
				if tc.restricted {
					require.True(t, *securityContext.RunAsNonRoot, sts.Name)
				}
				if tc.openShift {
					require.Nil(t, securityContext.FSGroup, sts.Name)
				} else {
					require.Equal(t, lokiGroupID, *securityContext.FSGroup, sts.Name)
				}
			}
			require.Equal(t, 4, statefulSets)
		})
	}
}
