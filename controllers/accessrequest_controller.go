package controllers

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/sets"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	accessv1alpha1 "github.com/example/access-operator/api/v1alpha1"
	"github.com/example/access-operator/internal/policy"
	"github.com/example/access-operator/internal/rbac"
)

const accessRequestFinalizer = "access.platform.example.com/finalizer"

type Clock interface {
	Now() time.Time
}

type RealClock struct{}

func (RealClock) Now() time.Time {
	return time.Now().UTC()
}

type AccessRequestReconciler struct {
	client.Client
	Scheme        *runtime.Scheme
	Clock         Clock
	SweepInterval time.Duration
}

// +kubebuilder:rbac:groups=access.platform.example.com,resources=accessrequests,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=access.platform.example.com,resources=accessrequests/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=access.platform.example.com,resources=accessrequests/finalizers,verbs=update
// +kubebuilder:rbac:groups=access.platform.example.com,resources=accesspolicies,verbs=get;list;watch
// +kubebuilder:rbac:groups=access.platform.example.com,resources=accessgrants,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=rbac.authorization.k8s.io,resources=rolebindings;clusterrolebindings,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=namespaces,verbs=get;list;watch

func (r *AccessRequestReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	var ar accessv1alpha1.AccessRequest
	if err := r.Get(ctx, req.NamespacedName, &ar); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	if ar.DeletionTimestamp != nil {
		return r.reconcileDelete(ctx, &ar)
	}

	if !containsString(ar.Finalizers, accessRequestFinalizer) {
		ar.Finalizers = append(ar.Finalizers, accessRequestFinalizer)
		if err := r.Update(ctx, &ar); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{Requeue: true}, nil
	}

	if ar.Status.Phase == "" {
		ar.Status.Phase = accessv1alpha1.AccessPhasePending
	}

	eval, err := r.evaluatePolicy(ctx, &ar)
	if err != nil {
		return ctrl.Result{}, err
	}

	if !eval.Allowed {
		setCondition(&ar, "Allowed", metav1.ConditionFalse, "PolicyDenied", eval.Reason)
		ar.Status.Phase = accessv1alpha1.AccessPhaseDenied
		if err := r.Status().Update(ctx, &ar); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, nil
	}

	ar.Status.PolicyRef = eval.PolicyName
	setCondition(&ar, "Allowed", metav1.ConditionTrue, "PolicyAllowed", "Request satisfies policy")

	if eval.NeedsApproval && !isApproved(&ar) {
		ar.Status.Phase = accessv1alpha1.AccessPhasePending
		setCondition(&ar, "Approved", metav1.ConditionFalse, "ApprovalPending", "Waiting for approval")
		if err := r.Status().Update(ctx, &ar); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, nil
	}

	if ar.Status.Window != nil {
		end := ar.Status.Window.EndTime.Time
		now := r.Clock.Now()
		if !now.Before(end) {
			logger.Info("grant expired, revoking", "accessRequest", req.NamespacedName.String(), "expiredAt", end)
			if err := r.revoke(ctx, &ar, accessv1alpha1.AccessPhaseExpired, "GrantExpired", "Grant reached endTime"); err != nil {
				return ctrl.Result{}, err
			}
			return ctrl.Result{}, nil
		}
		return ctrl.Result{RequeueAfter: end.Sub(now)}, nil
	}

	resolvedNamespaces, err := r.resolveNamespaces(ctx, &ar)
	if err != nil {
		return ctrl.Result{}, err
	}

	start := r.Clock.Now()
	end := start.Add(ar.Spec.Duration.Duration)
	bindingRefs, err := r.ensureBindings(ctx, &ar, resolvedNamespaces, end)
	if err != nil {
		return ctrl.Result{}, err
	}

	ar.Status.Phase = accessv1alpha1.AccessPhaseActive
	ar.Status.ResolvedNamespaces = resolvedNamespaces
	ar.Status.BindingRefs = bindingRefs
	ar.Status.Window = &accessv1alpha1.TimeWindow{
		StartTime: metav1.NewTime(start),
		EndTime:   metav1.NewTime(end),
	}
	setCondition(&ar, "Active", metav1.ConditionTrue, "GrantIssued", "RBAC bindings are active")

	if err := r.Status().Update(ctx, &ar); err != nil {
		return ctrl.Result{}, err
	}

	if err := r.upsertGrant(ctx, &ar); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{RequeueAfter: end.Sub(start)}, nil
}

func (r *AccessRequestReconciler) SetupWithManager(mgr ctrl.Manager) error {
	if r.Clock == nil {
		r.Clock = RealClock{}
	}
	if r.SweepInterval <= 0 {
		r.SweepInterval = 15 * time.Second
	}

	if err := mgr.Add(&expiredGrantSweeper{reconciler: r}); err != nil {
		return err
	}

	return ctrl.NewControllerManagedBy(mgr).
		For(&accessv1alpha1.AccessRequest{}).
		Complete(r)
}

func (r *AccessRequestReconciler) reconcileDelete(ctx context.Context, ar *accessv1alpha1.AccessRequest) (ctrl.Result, error) {
	if !containsString(ar.Finalizers, accessRequestFinalizer) {
		return ctrl.Result{}, nil
	}

	if err := r.deleteBindings(ctx, ar); err != nil {
		return ctrl.Result{}, err
	}

	var grant accessv1alpha1.AccessGrant
	if err := r.Get(ctx, types.NamespacedName{Name: grantName(ar)}, &grant); err == nil {
		if err := r.Delete(ctx, &grant); err != nil && !apierrors.IsNotFound(err) {
			return ctrl.Result{}, err
		}
	}

	ar.Finalizers = removeString(ar.Finalizers, accessRequestFinalizer)
	if err := r.Update(ctx, ar); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func (r *AccessRequestReconciler) evaluatePolicy(ctx context.Context, ar *accessv1alpha1.AccessRequest) (policy.EvaluationResult, error) {
	var policyList accessv1alpha1.AccessPolicyList
	if err := r.List(ctx, &policyList); err != nil {
		return policy.EvaluationResult{}, err
	}
	return policy.Evaluate(ar, policyList.Items), nil
}

func (r *AccessRequestReconciler) resolveNamespaces(ctx context.Context, ar *accessv1alpha1.AccessRequest) ([]string, error) {
	if ar.Spec.ClusterScope {
		return nil, nil
	}

	set := sets.New[string]()
	for _, ns := range ar.Spec.Namespaces {
		if ns != "" {
			set.Insert(ns)
		}
	}

	if ar.Spec.NamespaceSelector != nil {
		selector, err := metav1.LabelSelectorAsSelector(ar.Spec.NamespaceSelector)
		if err != nil {
			return nil, err
		}
		var namespaces corev1.NamespaceList
		if err := r.List(ctx, &namespaces, &client.ListOptions{LabelSelector: selector}); err != nil {
			return nil, err
		}
		for _, ns := range namespaces.Items {
			set.Insert(ns.Name)
		}
	}

	out := set.UnsortedList()
	sort.Strings(out)
	if len(out) == 0 {
		return nil, errors.New("no namespaces resolved for non-cluster-scoped request")
	}
	return out, nil
}

func (r *AccessRequestReconciler) ensureBindings(ctx context.Context, ar *accessv1alpha1.AccessRequest, namespaces []string, end time.Time) ([]accessv1alpha1.BindingReference, error) {
	refs := make([]accessv1alpha1.BindingReference, 0)
	grantID := string(ar.UID)

	if ar.Spec.ClusterScope {
		name := rbac.BindingNameCluster(ar)
		binding := rbac.BuildClusterRoleBinding(name, grantID, ar, end)
		if err := r.applyClusterRoleBinding(ctx, binding); err != nil {
			return nil, err
		}
		refs = append(refs, accessv1alpha1.BindingReference{Kind: "ClusterRoleBinding", Name: name})
		return refs, nil
	}

	for _, ns := range namespaces {
		name := rbac.BindingNameForNamespace(ar, ns)
		binding := rbac.BuildRoleBinding(name, ns, grantID, ar, end)
		if err := r.applyRoleBinding(ctx, binding); err != nil {
			return nil, err
		}
		refs = append(refs, accessv1alpha1.BindingReference{Kind: "RoleBinding", Name: name, Namespace: ns})
	}
	return refs, nil
}

func (r *AccessRequestReconciler) applyRoleBinding(ctx context.Context, desired *rbacv1.RoleBinding) error {
	var current rbacv1.RoleBinding
	nn := types.NamespacedName{Name: desired.Name, Namespace: desired.Namespace}
	if err := r.Get(ctx, nn, &current); err != nil {
		if apierrors.IsNotFound(err) {
			return r.Create(ctx, desired)
		}
		return err
	}

	current.Subjects = desired.Subjects
	current.RoleRef = desired.RoleRef
	current.Labels = desired.Labels
	return r.Update(ctx, &current)
}

func (r *AccessRequestReconciler) applyClusterRoleBinding(ctx context.Context, desired *rbacv1.ClusterRoleBinding) error {
	var current rbacv1.ClusterRoleBinding
	nn := types.NamespacedName{Name: desired.Name}
	if err := r.Get(ctx, nn, &current); err != nil {
		if apierrors.IsNotFound(err) {
			return r.Create(ctx, desired)
		}
		return err
	}

	current.Subjects = desired.Subjects
	current.RoleRef = desired.RoleRef
	current.Labels = desired.Labels
	return r.Update(ctx, &current)
}

func (r *AccessRequestReconciler) revoke(ctx context.Context, ar *accessv1alpha1.AccessRequest, phase accessv1alpha1.AccessPhase, reason, message string) error {
	if err := r.deleteBindings(ctx, ar); err != nil {
		return err
	}
	now := metav1.NewTime(r.Clock.Now())
	ar.Status.Phase = phase
	ar.Status.RevokedAt = &now
	setCondition(ar, "Active", metav1.ConditionFalse, reason, message)
	if err := r.Status().Update(ctx, ar); err != nil {
		return err
	}

	var grant accessv1alpha1.AccessGrant
	if err := r.Get(ctx, types.NamespacedName{Name: grantName(ar)}, &grant); err == nil {
		grant.Status.State = phase
		grant.Status.RevokedAt = &now
		setConditionGrant(&grant, "Active", metav1.ConditionFalse, reason, message)
		if err := r.Status().Update(ctx, &grant); err != nil {
			return err
		}
	}
	return nil
}

func (r *AccessRequestReconciler) deleteBindings(ctx context.Context, ar *accessv1alpha1.AccessRequest) error {
	for _, ref := range ar.Status.BindingRefs {
		switch ref.Kind {
		case "RoleBinding":
			binding := &rbacv1.RoleBinding{ObjectMeta: metav1.ObjectMeta{Name: ref.Name, Namespace: ref.Namespace}}
			if err := r.Delete(ctx, binding); err != nil && !apierrors.IsNotFound(err) {
				return err
			}
		case "ClusterRoleBinding":
			binding := &rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: ref.Name}}
			if err := r.Delete(ctx, binding); err != nil && !apierrors.IsNotFound(err) {
				return err
			}
		}
	}

	selector := labels.SelectorFromSet(map[string]string{
		rbac.LabelManagedBy: rbac.ManagedByValue,
		rbac.LabelGrantID:   string(ar.UID),
	})

	var roleBindings rbacv1.RoleBindingList
	if err := r.List(ctx, &roleBindings, &client.ListOptions{LabelSelector: selector}); err == nil {
		for i := range roleBindings.Items {
			_ = r.Delete(ctx, &roleBindings.Items[i])
		}
	}
	var clusterRoleBindings rbacv1.ClusterRoleBindingList
	if err := r.List(ctx, &clusterRoleBindings, &client.ListOptions{LabelSelector: selector}); err == nil {
		for i := range clusterRoleBindings.Items {
			_ = r.Delete(ctx, &clusterRoleBindings.Items[i])
		}
	}

	return nil
}

func (r *AccessRequestReconciler) upsertGrant(ctx context.Context, ar *accessv1alpha1.AccessRequest) error {
	if ar.Status.Window == nil {
		return nil
	}

	name := grantName(ar)
	var grant accessv1alpha1.AccessGrant
	err := r.Get(ctx, types.NamespacedName{Name: name}, &grant)
	if err != nil && !apierrors.IsNotFound(err) {
		return err
	}

	if apierrors.IsNotFound(err) {
		grant = accessv1alpha1.AccessGrant{
			TypeMeta: metav1.TypeMeta{APIVersion: accessv1alpha1.GroupVersion.String(), Kind: "AccessGrant"},
			ObjectMeta: metav1.ObjectMeta{
				Name: name,
				Labels: map[string]string{
					rbac.LabelManagedBy: rbac.ManagedByValue,
				},
			},
		}
	}

	grant.Spec = accessv1alpha1.AccessGrantSpec{
		RequestRef:         fmt.Sprintf("%s/%s", ar.Namespace, ar.Name),
		Subjects:           ar.Spec.Subjects,
		RoleRef:            ar.Spec.RoleRef,
		ClusterScope:       ar.Spec.ClusterScope,
		ResolvedNamespaces: ar.Status.ResolvedNamespaces,
		Window:             *ar.Status.Window,
		BindingRefs:        ar.Status.BindingRefs,
	}
	grant.Status.State = ar.Status.Phase
	setConditionGrant(&grant, "Active", metav1.ConditionTrue, "GrantIssued", "Grant is active")

	if apierrors.IsNotFound(err) {
		if err := r.Create(ctx, &grant); err != nil {
			return err
		}
		return r.Status().Update(ctx, &grant)
	}
	if err := r.Update(ctx, &grant); err != nil {
		return err
	}
	return r.Status().Update(ctx, &grant)
}

type expiredGrantSweeper struct {
	reconciler *AccessRequestReconciler
}

func (s *expiredGrantSweeper) Start(ctx context.Context) error {
	ticker := time.NewTicker(s.reconciler.SweepInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := s.reconciler.sweepExpired(ctx); err != nil {
				log.FromContext(ctx).Error(err, "expired grant sweep failed")
			}
		}
	}
}

func (r *AccessRequestReconciler) sweepExpired(ctx context.Context) error {
	var list accessv1alpha1.AccessRequestList
	if err := r.List(ctx, &list); err != nil {
		return err
	}

	now := r.Clock.Now()
	for i := range list.Items {
		item := &list.Items[i]
		if item.Status.Phase != accessv1alpha1.AccessPhaseActive || item.Status.Window == nil {
			continue
		}
		if now.Before(item.Status.Window.EndTime.Time) {
			continue
		}
		if err := r.revoke(ctx, item, accessv1alpha1.AccessPhaseExpired, "GrantExpired", "Grant reached endTime"); err != nil {
			return err
		}
	}
	return nil
}

func grantName(ar *accessv1alpha1.AccessRequest) string {
	return fmt.Sprintf("grant-%s-%s", ar.Namespace, ar.Name)
}

func isApproved(ar *accessv1alpha1.AccessRequest) bool {
	for _, c := range ar.Status.Conditions {
		if c.Type == "Approved" && c.Status == metav1.ConditionTrue {
			return true
		}
	}
	return false
}

func setCondition(ar *accessv1alpha1.AccessRequest, conditionType string, status metav1.ConditionStatus, reason, message string) {
	apimeta.SetStatusCondition(&ar.Status.Conditions, metav1.Condition{
		Type:               conditionType,
		Status:             status,
		Reason:             reason,
		Message:            message,
		LastTransitionTime: metav1.Now(),
	})
}

func setConditionGrant(grant *accessv1alpha1.AccessGrant, conditionType string, status metav1.ConditionStatus, reason, message string) {
	apimeta.SetStatusCondition(&grant.Status.Conditions, metav1.Condition{
		Type:               conditionType,
		Status:             status,
		Reason:             reason,
		Message:            message,
		LastTransitionTime: metav1.Now(),
	})
}

func containsString(items []string, item string) bool {
	for _, s := range items {
		if s == item {
			return true
		}
	}
	return false
}

func removeString(items []string, item string) []string {
	out := make([]string, 0, len(items))
	for _, s := range items {
		if s != item {
			out = append(out, s)
		}
	}
	return out
}

var _ reconcile.Reconciler = (*AccessRequestReconciler)(nil)
