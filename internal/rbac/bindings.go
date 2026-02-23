package rbac

import (
	"fmt"
	"time"

	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	accessv1alpha1 "github.com/example/access-operator/api/v1alpha1"
)

const (
	LabelManagedBy = "access.platform.example.com/managed-by"
	LabelGrantID   = "access.platform.example.com/grant-id"
	LabelExpiresAt = "access.platform.example.com/expires-at"
	ManagedByValue = "access-operator"
)

func BuildRoleBinding(name, namespace, grantID string, req *accessv1alpha1.AccessRequest, end time.Time) *rbacv1.RoleBinding {
	return &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
			Labels: map[string]string{
				LabelManagedBy: ManagedByValue,
				LabelGrantID:   grantID,
				LabelExpiresAt: end.Format(time.RFC3339),
			},
		},
		RoleRef: rbacv1.RoleRef{
			APIGroup: rbacv1.GroupName,
			Kind:     req.Spec.RoleRef.Kind,
			Name:     req.Spec.RoleRef.Name,
		},
		Subjects: toKubeSubjects(req.Spec.Subjects),
	}
}

func BuildClusterRoleBinding(name, grantID string, req *accessv1alpha1.AccessRequest, end time.Time) *rbacv1.ClusterRoleBinding {
	return &rbacv1.ClusterRoleBinding{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
			Labels: map[string]string{
				LabelManagedBy: ManagedByValue,
				LabelGrantID:   grantID,
				LabelExpiresAt: end.Format(time.RFC3339),
			},
		},
		RoleRef: rbacv1.RoleRef{
			APIGroup: rbacv1.GroupName,
			Kind:     req.Spec.RoleRef.Kind,
			Name:     req.Spec.RoleRef.Name,
		},
		Subjects: toKubeSubjects(req.Spec.Subjects),
	}
}

func BindingNameForNamespace(req *accessv1alpha1.AccessRequest, namespace string) string {
	return fmt.Sprintf("ar-%s-%s", req.Name, namespace)
}

func BindingNameCluster(req *accessv1alpha1.AccessRequest) string {
	return fmt.Sprintf("ar-%s-cluster", req.Name)
}

func toKubeSubjects(subjects []accessv1alpha1.SubjectRef) []rbacv1.Subject {
	out := make([]rbacv1.Subject, 0, len(subjects))
	for _, s := range subjects {
		out = append(out, rbacv1.Subject{
			Kind:      s.Kind,
			Name:      s.Name,
			Namespace: s.Namespace,
		})
	}
	return out
}
