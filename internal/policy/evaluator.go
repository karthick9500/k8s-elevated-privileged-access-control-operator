package policy

import (
	"fmt"
	"regexp"
	"slices"

	accessv1alpha1 "github.com/example/access-operator/api/v1alpha1"
)

type EvaluationResult struct {
	Allowed       bool
	NeedsApproval bool
	PolicyName    string
	Reason        string
}

func Evaluate(req *accessv1alpha1.AccessRequest, policies []accessv1alpha1.AccessPolicy) EvaluationResult {
	for _, p := range policies {
		if req.Spec.PolicyRef != "" && p.Name != req.Spec.PolicyRef {
			continue
		}
		if !validateRole(req, &p) {
			continue
		}
		if !validateDuration(req, &p) {
			continue
		}
		if !validateSubjects(req, &p) {
			continue
		}
		if req.Spec.ClusterScope && !p.Spec.AllowClusterScope {
			continue
		}
		if p.Spec.DenyClusterAdmin && req.Spec.RoleRef.Name == "cluster-admin" {
			return EvaluationResult{Allowed: false, PolicyName: p.Name, Reason: "cluster-admin is denied by policy"}
		}

		return EvaluationResult{
			Allowed:       true,
			NeedsApproval: p.Spec.ApprovalRequired,
			PolicyName:    p.Name,
		}
	}

	return EvaluationResult{Allowed: false, Reason: "no matching policy permits this request"}
}

func validateRole(req *accessv1alpha1.AccessRequest, p *accessv1alpha1.AccessPolicy) bool {
	if len(p.Spec.AllowedRoleRefs) == 0 {
		return false
	}
	for _, role := range p.Spec.AllowedRoleRefs {
		if role.Kind == req.Spec.RoleRef.Kind && role.Name == req.Spec.RoleRef.Name {
			return true
		}
	}
	return false
}

func validateDuration(req *accessv1alpha1.AccessRequest, p *accessv1alpha1.AccessPolicy) bool {
	if p.Spec.MaxDuration.Duration <= 0 {
		return false
	}
	return req.Spec.Duration.Duration > 0 && req.Spec.Duration.Duration <= p.Spec.MaxDuration.Duration
}

func validateSubjects(req *accessv1alpha1.AccessRequest, p *accessv1alpha1.AccessPolicy) bool {
	if len(p.Spec.AllowedSubjects) == 0 {
		return false
	}
	for _, subject := range req.Spec.Subjects {
		s := fmt.Sprintf("%s:%s", subject.Kind, subject.Name)
		if !matchesAny(s, p.Spec.AllowedSubjects) {
			return false
		}
		if p.Spec.DenySystemMasters && subject.Kind == "Group" && subject.Name == "system:masters" {
			return false
		}
	}
	return true
}

func matchesAny(input string, patterns []string) bool {
	for _, p := range patterns {
		if slices.Contains([]string{input, "*"}, p) {
			return true
		}
		rgx, err := regexp.Compile(p)
		if err == nil && rgx.MatchString(input) {
			return true
		}
	}
	return false
}
