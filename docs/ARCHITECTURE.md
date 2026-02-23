# Access Operator Architecture

## Goals

- Deliver temporary, policy-constrained RBAC access.
- Work in multi-tenant Kubernetes environments.
- Support namespace-scoped and cluster-scoped grants.
- Guarantee deterministic revoke behavior with auditability.

## Non-goals

- Replacing enterprise identity providers.
- Persisting approvals outside Kubernetes.
- Long-term role engineering (operator binds existing roles).

## Control Plane Components

- `AccessRequestReconciler`:
  - Validates request via `AccessPolicy`.
  - Issues RBAC bindings.
  - Schedules precise expiry requeue.
  - Revokes and records grant lifecycle.
- `ExpiredGrantSweeper`:
  - Runs every `sweep-interval` (default 15s).
  - Revokes overdue active grants after crashes/restarts.
- `Policy evaluator`:
  - Enforces role allow-list, duration cap, subject patterns.

## Data Model

### AccessPolicy (cluster-scoped)

Defines allowable access envelope per tenant cohort:

- Subject regex allow-list (`allowedSubjects`)
- Role allow-list (`allowedRoleRefs`)
- `maxDuration`
- `allowClusterScope`
- `approvalRequired`
- Security hardening flags (`denySystemMasters`, `denyClusterAdmin`)

### AccessRequest (namespaced)

Tenant-submitted intent:

- `subjects`
- namespace list/selector or `clusterScope`
- `roleRef`
- `duration`
- reason/ticket metadata
- optional `policyRef`

### AccessGrant (cluster-scoped)

Operator-owned materialized grant:

- immutable source request ref
- resolved scope and time window
- all binding references
- lifecycle state

## Reconciliation Sequence

1. Load `AccessRequest`.
2. Ensure finalizer for cleanup safety.
3. Evaluate against `AccessPolicy` set.
4. If denied: set `Denied` phase and condition.
5. If approval required and absent: hold in `Pending`.
6. Resolve namespace scope.
7. Create/update RoleBinding(s) or ClusterRoleBinding.
8. Set `Active` status and `Window`.
9. Upsert `AccessGrant`.
10. Requeue at endTime.
11. At/after expiry: delete bindings, mark `Expired`.

## Revocation Model

Primary revoke path:

- Timer-based requeue at exact endTime.
- Deterministic delete using status binding refs.

Safety paths:

- Label-based fallback deletion (`grant-id`).
- Periodic sweeper for missed timers.
- Finalizer cleanup during request deletion.

## Security and Tenancy

- Tenant only creates requests in tenant namespace.
- Operator enforces centralized policy boundaries.
- Policy prevents subject/role escalation.
- Access artifacts are labeled and traceable.

## Observability (recommended extensions)

- Prometheus counters/gauges:
  - `access_requests_total`
  - `access_grants_active`
  - `access_revocations_total`
  - `access_sweep_errors_total`
- Structured logs with request ID, tenant namespace, grant window.
- Kubernetes Events on issue/revoke.

## Admission Webhook (recommended)

For stricter enterprise posture, add validating admission:

- Reject invalid combinations before persistence.
- Enforce required metadata (`ticketId`, `reason`).
- Block forbidden roles/subjects independent of reconcile path.

## Known Constraints

- Kubernetes RBAC propagation is near-real-time, not mathematically instantaneous.
- For immediate hard cut-off semantics, combine with admission-time deny and short-lived credentials.
