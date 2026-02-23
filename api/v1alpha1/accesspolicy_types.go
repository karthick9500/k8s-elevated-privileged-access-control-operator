package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,shortName=apol

type AccessPolicy struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AccessPolicySpec   `json:"spec,omitempty"`
	Status AccessPolicyStatus `json:"status,omitempty"`
}

type AccessPolicySpec struct {
	TenantSelector        metav1.LabelSelector `json:"tenantSelector,omitempty"`
	NamespaceSelector     metav1.LabelSelector `json:"namespaceSelector,omitempty"`
	AllowedSubjects       []string             `json:"allowedSubjects,omitempty"`
	AllowedRoleRefs       []RoleReference      `json:"allowedRoleRefs,omitempty"`
	MaxDuration           metav1.Duration      `json:"maxDuration,omitempty"`
	AllowClusterScope     bool                 `json:"allowClusterScope,omitempty"`
	ApprovalRequired      bool                 `json:"approvalRequired,omitempty"`
	DenySystemMasters     bool                 `json:"denySystemMasters,omitempty"`
	DenyClusterAdmin      bool                 `json:"denyClusterAdmin,omitempty"`
	DenyPrivilegeWildcard bool                 `json:"denyPrivilegeWildcard,omitempty"`
}

type AccessPolicyStatus struct {
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`
}

// +kubebuilder:object:root=true

type AccessPolicyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AccessPolicy `json:"items"`
}
