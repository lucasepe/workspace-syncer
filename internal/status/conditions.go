package status

import (
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	platformv1 "github.com/lucasepe/workspace-syncer/api/v1alpha1"
)

// SetCondition upserts a status condition using Kubernetes condition conventions.
func SetCondition(workspace *platformv1.Workspace, conditionType string, conditionStatus metav1.ConditionStatus, reason, message string) {
	meta := metav1.Condition{
		Type:               conditionType,
		Status:             conditionStatus,
		Reason:             reason,
		Message:            message,
		ObservedGeneration: workspace.Generation,
		LastTransitionTime: metav1.Now(),
	}

	apimeta.SetStatusCondition(&workspace.Status.Conditions, meta)
}

// MarkReady records a successful reconciliation.
func MarkReady(workspace *platformv1.Workspace, synced int32) {
	workspace.Status.ObservedGeneration = workspace.Generation
	workspace.Status.SyncedConfigMaps = synced
	SetCondition(workspace, platformv1.ConditionTargetNamespaceReady, metav1.ConditionTrue, "NamespaceReady", "The target namespace exists.")
	SetCondition(workspace, platformv1.ConditionSynced, metav1.ConditionTrue, "ConfigMapsSynced", "ConfigMaps are synchronized.")
	SetCondition(workspace, platformv1.ConditionReady, metav1.ConditionTrue, "Reconciled", "Workspace reconciliation completed.")
}

// MarkNotReady records a failed reconciliation in Workspace status.
func MarkNotReady(workspace *platformv1.Workspace, reason, message string) {
	workspace.Status.ObservedGeneration = workspace.Generation
	SetCondition(workspace, platformv1.ConditionReady, metav1.ConditionFalse, reason, message)
}
