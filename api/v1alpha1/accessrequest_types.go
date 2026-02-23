package v1alpha1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// +kubebuilder:validation:Enum=Pending;Approved;Denied;Active;Expired;Revoked

type AccessPhase string

const (
	AccessPhasePending  AccessPhase = "Pending"
	AccessPhaseApproved AccessPhase = "Approved"
	AccessPhaseDenied   AccessPhase = "Denied"
	AccessPhaseActive   AccessPhase = "Active"
	AccessPhaseExpired  AccessPhase = "Expired"
	AccessPhaseRevoked  AccessPhase = "Revoked"
)

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,shortName=areq

type AccessRequest struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AccessRequestSpec   `json:"spec,omitempty"`
	Status AccessRequestStatus `json:"status,omitempty"`
}

type AccessRequestSpec struct {
	Subjects          []SubjectRef          `json:"subjects"`
	Namespaces        []string              `json:"namespaces,omitempty"`
	NamespaceSelector *metav1.LabelSelector `json:"namespaceSelector,omitempty"`
	ClusterScope      bool                  `json:"clusterScope,omitempty"`
	RoleRef           RoleReference         `json:"roleRef"`
	Duration          metav1.Duration       `json:"duration"`
	Reason            string                `json:"reason,omitempty"`
	TicketID          string                `json:"ticketId,omitempty"`
	PolicyRef         string                `json:"policyRef,omitempty"`
}

type AccessRequestStatus struct {
	Phase              AccessPhase        `json:"phase,omitempty"`
	PolicyRef          string             `json:"policyRef,omitempty"`
	ResolvedNamespaces []string           `json:"resolvedNamespaces,omitempty"`
	Window             *TimeWindow        `json:"window,omitempty"`
	BindingRefs        []BindingReference `json:"bindingRefs,omitempty"`
	RevokedAt          *metav1.Time       `json:"revokedAt,omitempty"`
	Conditions         []metav1.Condition `json:"conditions,omitempty"`
}

type BindingReference struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Namespace string `json:"namespace,omitempty"`
}

// +kubebuilder:object:root=true

type AccessRequestList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AccessRequest `json:"items"`
}
