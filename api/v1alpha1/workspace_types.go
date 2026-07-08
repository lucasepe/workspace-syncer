package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	// ConditionReady reports whether the Workspace has reconciled successfully.
	ConditionReady = "Ready"
	// ConditionSynced reports whether the configured resources are synchronized.
	ConditionSynced = "Synced"
	// ConditionTargetNamespaceReady reports whether the target namespace is ready.
	ConditionTargetNamespaceReady = "TargetNamespaceReady"
)

// WorkspaceSpec describes the desired state for a tenant workspace.
type WorkspaceSpec struct {
	// SourceNamespace is the tenant namespace to read ConfigMaps from.
	// +kubebuilder:validation:MinLength=1
	SourceNamespace string `json:"sourceNamespace"`

	// TargetNamespace is the managed namespace to write synchronized resources to.
	// When empty, the controller derives a name from the Workspace name.
	// +optional
	TargetNamespace string `json:"targetNamespace"`

	// Sync selects which resource types should be synchronized.
	Sync WorkspaceSyncSpec `json:"sync,omitempty"`

	// Limits protects the controller from syncing unexpectedly large inputs.
	Limits WorkspaceLimitsSpec `json:"limits,omitempty"`
}

// WorkspaceSyncSpec contains resource-specific synchronization switches.
type WorkspaceSyncSpec struct {
	// ConfigMaps enables ConfigMap synchronization from source to target namespace.
	ConfigMaps bool `json:"configMaps,omitempty"`
}

// WorkspaceLimitsSpec contains safety limits for reconciliation.
type WorkspaceLimitsSpec struct {
	// MaxConfigMaps is the maximum number of ConfigMaps allowed in the source namespace.
	// +kubebuilder:validation:Minimum=0
	MaxConfigMaps int32 `json:"maxConfigMaps,omitempty"`
}

// WorkspaceStatus captures the observed state of a Workspace.
type WorkspaceStatus struct {
	ObservedGeneration int64              `json:"observedGeneration,omitempty"`
	SyncedConfigMaps   int32              `json:"syncedConfigMaps,omitempty"`
	Conditions         []metav1.Condition `json:"conditions,omitempty"`
}

// Workspace declares a managed target namespace synchronized from a source namespace.
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,shortName=wsp
type Workspace struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   WorkspaceSpec   `json:"spec,omitempty"`
	Status WorkspaceStatus `json:"status,omitempty"`
}

// WorkspaceList contains a list of Workspace resources.
// +kubebuilder:object:root=true
type WorkspaceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Workspace `json:"items"`
}

func init() {
	SchemeBuilder.Register(&Workspace{}, &WorkspaceList{})
}
