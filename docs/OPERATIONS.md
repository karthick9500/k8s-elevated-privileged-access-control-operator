# Operations Guide

## Lifecycle

1. Platform team defines `AccessPolicy` objects.
2. Tenant submits `AccessRequest`.
3. Operator evaluates policy.
4. If approved and allowed, operator creates bindings and marks request `Active`.
5. At `endTime`, operator revokes and marks request `Expired`.

## Manual Approval

Set approval condition to true:

```bash
kubectl patch accessrequest breakglass-view -n tenant-a --type='merge' \
  -p '{"status":{"conditions":[{"type":"Approved","status":"True","reason":"ManagerApproved","message":"Approved by on-call"}]}}' \
  --subresource=status
```

## Emergency Revoke

Delete or patch request phase to force reconcile:

```bash
kubectl delete accessrequest breakglass-view -n tenant-a
```

The finalizer revokes generated RoleBindings/ClusterRoleBindings before delete completes.

## Observability hooks to add

- Alerts:
  - sweeper failures > 0
  - grants active above threshold
  - grants past endTime still active
- Dashboard:
  - active grants by tenant
  - denied requests by policy
  - revocation latency percentile

## Hardening checklist

- Enable validating webhook for request schema + policy constraints.
- Require `ticketId` and `reason` fields.
- Deny `cluster-admin` and `system:masters` globally.
- Use dedicated operator namespace and restricted service account.
- Turn on API audit logging and retain request/grant history.
