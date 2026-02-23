# Access Operator

A Kubernetes operator for time-bound RBAC access in multi-tenant clusters.

## What it does

- Accepts `AccessRequest` objects from tenant namespaces.
- Evaluates request against cluster-level `AccessPolicy`.
- Optionally gates on approval.
- Creates RoleBindings/ClusterRoleBindings with expiration metadata.
- Revokes access at end time and updates status/audit state.
- Maintains a periodic sweeper to recover missed expirations.

## API Objects

- `AccessPolicy` (cluster-scoped): constraints and allow-list.
- `AccessRequest` (namespaced): user/team asks for temporary access.
- `AccessGrant` (cluster-scoped): operator-owned materialized grant record.

## Quick Start

1. Install CRDs:
   - `kubectl apply -f config/crd/bases/`
2. Deploy operator (build your image and deploy manifests).
3. Apply sample policy and request:
   - `kubectl apply -f config/samples/policy.yaml`
   - `kubectl apply -f config/samples/request.yaml`

## Approval flow

`AccessPolicy.spec.approvalRequired=true` keeps requests in `Pending` phase until a controller or trusted automation sets `status.conditions[type=Approved]=True` on the request.

## Production recommendations

- Use admission webhooks to reject invalid/escalating requests pre-persist.
- Restrict operator service account to only required verbs.
- Prefer a curated ClusterRole catalog; avoid arbitrary role creation.
- Emit metrics and alerts for active grants and sweep failures.

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for detailed design.
