package v1alpha1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,shortName=agrant

type AccessGrant struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AccessGrantSpec   `json:"spec,omitempty"`
	Status AccessGrantStatus `json:"status,omitempty"`
}

type AccessGrantSpec struct {
	RequestRef         string             `json:"requestRef"`
	Subjects           []SubjectRef       `json:"subjects"`
	RoleRef            RoleReference      `json:"roleRef"`
	ClusterScope       bool               `json:"clusterScope,omitempty"`
	ResolvedNamespaces []string           `json:"resolvedNamespaces,omitempty"`
	Window             TimeWindow         `json:"window"`
	BindingRefs        []BindingReference `json:"bindingRefs,omitempty"`
}

type AccessGrantStatus struct {
	State              AccessPhase        `json:"state,omitempty"`
	RevokedAt          *metav1.Time       `json:"revokedAt,omitempty"`
	ObservedGeneration int64              `json:"observedGeneration,omitempty"`
	Conditions         []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true

type AccessGrantList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AccessGrant `json:"items"`
}
