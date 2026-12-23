package manifests

import (
	"dario.cat/mergo"
	"github.com/ViaQ/logerr/v2/kverrors"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// lokiGroupID is the group of the non-root user in the Loki image.
const lokiGroupID int64 = 10001

// configureVolumePermissions makes the volumes of all StatefulSets writable for the Loki user.
func configureVolumePermissions(objs []client.Object) {
	for _, obj := range objs {
		sts, ok := obj.(*appsv1.StatefulSet)
		if !ok {
			continue
		}

		podSpec := &sts.Spec.Template.Spec
		if podSpec.SecurityContext == nil {
			podSpec.SecurityContext = &corev1.PodSecurityContext{}
		}
		podSpec.SecurityContext.FSGroup = new(lokiGroupID)
		// Avoids changing the owner of every file on each start.
		podSpec.SecurityContext.FSGroupChangePolicy = new(corev1.FSGroupChangeOnRootMismatch)
	}
}

func configurePodSpecForRestrictedStandard(podSpec *corev1.PodSpec) error {
	podSecurityContext := corev1.PodSpec{
		SecurityContext: &corev1.PodSecurityContext{
			RunAsNonRoot: new(true),
			SeccompProfile: &corev1.SeccompProfile{
				Type: corev1.SeccompProfileTypeRuntimeDefault,
			},
		},
	}

	containerSecurityContext := corev1.Container{
		SecurityContext: &corev1.SecurityContext{
			AllowPrivilegeEscalation: new(false),
			Capabilities: &corev1.Capabilities{
				Drop: []corev1.Capability{"ALL"},
			},
		},
	}

	for i, container := range podSpec.Containers {
		if err := mergo.Merge(&container, containerSecurityContext, mergo.WithOverride); err != nil {
			return err
		}
		podSpec.Containers[i] = container
	}

	if err := mergo.Merge(podSpec, podSecurityContext, mergo.WithOverride); err != nil {
		return kverrors.Wrap(err, "failed to merge pod security context")
	}

	return nil
}
