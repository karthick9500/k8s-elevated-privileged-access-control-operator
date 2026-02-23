package v1alpha1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

type SubjectRef struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Namespace string `json:"namespace,omitempty"`
}

type RoleReference struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type TimeWindow struct {
	StartTime metav1.Time `json:"startTime"`
	EndTime   metav1.Time `json:"endTime"`
}
