package syncer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	platformv1 "github.com/lucasepe/workspace-syncer/api/v1alpha1"
	"github.com/lucasepe/workspace-syncer/internal/ownership"
)

// ConfigMapSyncer synchronizes ConfigMaps for a Workspace.
type ConfigMapSyncer struct {
	Client client.Client
}

// Sync copies source ConfigMaps into the Workspace target namespace.
func (s *ConfigMapSyncer) Sync(ctx context.Context, workspace *platformv1.Workspace) (int32, error) {
	if !workspace.Spec.Sync.ConfigMaps {
		return 0, s.deleteManagedConfigMaps(ctx, workspace)
	}

	sourceNamespace := workspace.Spec.SourceNamespace
	targetNamespace := ownership.TargetNamespaceFor(workspace)

	var sources corev1.ConfigMapList
	if err := s.Client.List(ctx, &sources, client.InNamespace(sourceNamespace)); err != nil {
		return 0, err
	}

	limit := workspace.Spec.Limits.MaxConfigMaps
	if limit > 0 && int32(len(sources.Items)) > limit {
		return 0, fmt.Errorf("source namespace %q has %d ConfigMaps, limit is %d", sourceNamespace, len(sources.Items), limit)
	}

	seen := map[string]struct{}{}
	var synced int32
	for i := range sources.Items {
		source := &sources.Items[i]
		desired := translateConfigMap(workspace, source, targetNamespace)
		seen[desired.Name] = struct{}{}

		if err := s.applyConfigMap(ctx, desired); err != nil {
			return synced, err
		}
		synced++
	}

	if err := s.deleteOrphans(ctx, workspace, targetNamespace, seen); err != nil {
		return synced, err
	}

	return synced, nil
}

// translateConfigMap builds the desired target ConfigMap from a source ConfigMap.
func translateConfigMap(workspace *platformv1.Workspace, source *corev1.ConfigMap, targetNamespace string) *corev1.ConfigMap {
	desired := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: targetNamespace,
			Name:      ownership.TargetConfigMapName(source),
			Labels:    ownership.LabelsFor(workspace, source),
		},
		Data:       maps.Clone(source.Data),
		BinaryData: maps.Clone(source.BinaryData),
	}

	hash := desiredHash(desired)
	desired.Annotations = ownership.AnnotationsFor(source, hash)
	return desired
}

// desiredHash returns a stable fingerprint for the fields managed by this controller.
func desiredHash(cm *corev1.ConfigMap) string {
	type stableConfigMap struct {
		Data       map[string]string `json:"data,omitempty"`
		BinaryData map[string][]byte `json:"binaryData,omitempty"`
		Labels     map[string]string `json:"labels,omitempty"`
	}

	payload := stableConfigMap{
		Data:       cm.Data,
		BinaryData: cm.BinaryData,
		Labels:     cm.Labels,
	}

	b, _ := json.Marshal(payload)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// applyConfigMap creates or updates the target ConfigMap.
func (s *ConfigMapSyncer) applyConfigMap(ctx context.Context, desired *corev1.ConfigMap) error {
	current := &corev1.ConfigMap{}
	key := types.NamespacedName{Namespace: desired.Namespace, Name: desired.Name}
	err := s.Client.Get(ctx, key, current)
	if apierrors.IsNotFound(err) {
		if err := s.Client.Create(ctx, desired); err != nil {
			if apierrors.IsAlreadyExists(err) {
				// The namespace controller can create kube-root-ca.crt between our GET and CREATE.
				return s.updateExistingConfigMap(ctx, key, desired)
			}
			return err
		}
		return nil
	}
	if err != nil {
		return err
	}

	return s.updateConfigMapIfNeeded(ctx, current, desired)
}

// updateExistingConfigMap fetches an object that appeared after a create attempt.
func (s *ConfigMapSyncer) updateExistingConfigMap(ctx context.Context, key types.NamespacedName, desired *corev1.ConfigMap) error {
	current := &corev1.ConfigMap{}
	if err := s.Client.Get(ctx, key, current); err != nil {
		return err
	}
	return s.updateConfigMapIfNeeded(ctx, current, desired)
}

// updateConfigMapIfNeeded patches only when the managed content changed.
func (s *ConfigMapSyncer) updateConfigMapIfNeeded(ctx context.Context, current, desired *corev1.ConfigMap) error {
	if current.Annotations[ownership.AnnotationLastAppliedHash] == desired.Annotations[ownership.AnnotationLastAppliedHash] {
		return nil
	}

	before := current.DeepCopy()
	current.Labels = desired.Labels
	current.Annotations = desired.Annotations
	current.Data = desired.Data
	current.BinaryData = desired.BinaryData
	return s.Client.Patch(ctx, current, client.MergeFrom(before))
}

// deleteManagedConfigMaps removes all ConfigMaps managed for a Workspace.
func (s *ConfigMapSyncer) deleteManagedConfigMaps(ctx context.Context, workspace *platformv1.Workspace) error {
	return s.deleteOrphans(ctx, workspace, ownership.TargetNamespaceFor(workspace), map[string]struct{}{})
}

// deleteOrphans deletes managed ConfigMaps that are no longer present in the desired set.
func (s *ConfigMapSyncer) deleteOrphans(ctx context.Context, workspace *platformv1.Workspace, namespace string, seen map[string]struct{}) error {
	var targets corev1.ConfigMapList
	if err := s.Client.List(
		ctx,
		&targets,
		client.InNamespace(namespace),
		client.MatchingLabels(ownership.SelectorForWorkspace(workspace.Name)),
	); err != nil {
		if apierrors.IsNotFound(err) {
			return nil
		}
		return err
	}

	for i := range targets.Items {
		target := &targets.Items[i]
		if _, ok := seen[target.Name]; ok {
			continue
		}
		if err := s.Client.Delete(ctx, target); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
	}

	return nil
}
