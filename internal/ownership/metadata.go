package ownership

import (
	"fmt"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	platformv1 "github.com/lucasepe/workspace-syncer/api/v1alpha1"
)

const (
	// LabelManagedBy marks resources managed by this controller.
	LabelManagedBy = "workspace-syncer.example.io/managed-by"
	// LabelWorkspace stores the owning Workspace name.
	LabelWorkspace = "workspace-syncer.example.io/workspace"
	// LabelSourceNamespace stores the original source namespace.
	LabelSourceNamespace = "workspace-syncer.example.io/source-namespace"
	// LabelSourceName stores the original source object name.
	LabelSourceName = "workspace-syncer.example.io/source-name"

	// AnnotationSourceUID stores the source object UID for traceability.
	AnnotationSourceUID = "workspace-syncer.example.io/source-uid"
	// AnnotationLastAppliedHash stores the last applied desired-state hash.
	AnnotationLastAppliedHash = "workspace-syncer.example.io/last-applied-hash"

	// ManagedByValue is the common value used by ownership labels.
	ManagedByValue = "workspace-syncer"
)

// LabelsFor returns the ownership labels placed on a synchronized object.
func LabelsFor(workspace *platformv1.Workspace, source metav1.Object) map[string]string {
	return map[string]string{
		LabelManagedBy:       ManagedByValue,
		LabelWorkspace:       workspace.Name,
		LabelSourceNamespace: source.GetNamespace(),
		LabelSourceName:      source.GetName(),
	}
}

// AnnotationsFor returns traceability and change-detection annotations.
func AnnotationsFor(source metav1.Object, hash string) map[string]string {
	return map[string]string{
		AnnotationSourceUID:       string(source.GetUID()),
		AnnotationLastAppliedHash: hash,
	}
}

// SelectorForWorkspace selects resources managed for one Workspace.
func SelectorForWorkspace(workspaceName string) map[string]string {
	return map[string]string{
		LabelManagedBy: ManagedByValue,
		LabelWorkspace: workspaceName,
	}
}

// TargetConfigMapName returns the target name for a synchronized ConfigMap.
func TargetConfigMapName(source *corev1.ConfigMap) string {
	return source.Name
}

// TargetNamespaceFor returns the explicit or derived target namespace for a Workspace.
func TargetNamespaceFor(workspace *platformv1.Workspace) string {
	if workspace.Spec.TargetNamespace != "" {
		return workspace.Spec.TargetNamespace
	}
	return fmt.Sprintf("managed-%s", workspace.Name)
}
