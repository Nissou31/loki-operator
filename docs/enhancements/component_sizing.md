---
title: Custom Component Sizing
authors:
  - "@Nissou31"
reviewers:
  - TBD
draft: false
menu:
  docs:
    parent: "enhancements"
weight: 100
toc: true
---

## Summary

The `size` of a `LokiStack` sets the CPU, memory and volume sizes of all components. This proposal adds optional fields to override these values per component, so a `LokiStack` can fit clusters and workloads that do not match a predefined size.

## Motivation

Without the ruler, the smallest size meant for production, `1x.pico`, requests about 6.8 CPUs, 16Gi of memory and 590Gi of volumes. The only smaller size, `1x.demo`, has no resource requests and no high availability. Small clusters have no option in between, and larger ones cannot adjust a single component without moving the whole stack to another size.

### Goals

- Override CPU and memory requests and limits per component.
- Set the data and write-ahead log volume sizes per component.
- Keep the behavior of every existing `LokiStack` unchanged.

### Non-Goals

- Resize the volumes of an existing `LokiStack`.
- Add or change predefined sizes.
- Autoscaling.

## Proposal

### API Extensions

`LokiComponentSpec` gets three optional fields:

```yaml
spec:
  size: 1x.pico
  template:
    ingester:
      resources:
        requests:
          cpu: 200m
          memory: 1Gi
        limits:
          memory: 2Gi
      storageSize: 5Gi
      walStorageSize: 10Gi
```

- `resources` replaces only the listed resources. All others keep the value of the `size`.
- If a limit is lower than the request set by the `size`, the request is lowered to the limit. Otherwise Kubernetes would reject the pod.
- `useRequestsAsLimits` uses the custom requests. An explicit limit takes precedence.
- `storageSize` is supported for the compactor, index gateway, ingester and ruler, `walStorageSize` for the ingester and ruler. The CRD rejects them on other components.

The webhook rejects a request above its limit and a storage size that is not positive.

### Implementation Details/Notes/Constraints

The overrides are applied to the values of the `size` before the manifests are built. The Loki settings derived from them, `max_concurrent` of the querier and `replay_memory_ceiling` of the ingester, therefore follow the custom values.

`volumeClaimTemplates` of a StatefulSet are immutable and the operator does not update them. A changed storage size only applies to newly created StatefulSets, and the webhook returns a warning. This is already the case today when the `size` changes.

### Risks and Mitigations

- **Values that are too low.** Users can choose values that make Loki unstable. The predefined sizes remain the default and the recommended option.
- **Ingester memory.** `replay_memory_ceiling` is never below 512Mi. An ingester with a memory limit below 1Gi can run out of memory while replaying the write-ahead log.

## Design Details

### Open Questions

- Should the operator report a custom sizing in the `LokiStack` status, for example as a warning condition?

## Drawbacks

More combinations of settings are possible, which makes support harder than with predefined sizes only.

## Alternatives

- **More predefined sizes.** Every new size needs testing and still does not fit all workloads.
- **Use `corev1.ResourceRequirements`.** It also contains `claims`, which need matching pod-level resource claims that the operator does not support.
