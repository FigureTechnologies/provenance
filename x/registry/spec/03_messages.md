# Registry Messages

The `x/registry` module provides `Msg` endpoints for creating, managing, and governing registry entries, registry classes, pending multi-party role changes, and batch role updates.
Every message accepts an audit `reason` (max 512 bytes; plain reference or hash/checksum) and an optional cross-reference `memo` (max 256 bytes, e.g., to link async updates to a settlement transaction).
A non-blank `reason` is required on every maintainer-privileged operation.

---
<!-- TOC 2 2 -->
  - [RegisterNFT](#registernft)
  - [Role authorization](#role-authorization)
  - [GrantRole](#grantrole)
  - [RevokeRole](#revokerole)
  - [UnregisterNFT](#unregisternft)
  - [RegistryBulkUpdate](#registrybulkupdate)
  - [SetRoles](#setroles)
  - [ProposeRoleChange](#proposerolechange)
  - [ApproveRoleChange](#approverolechange)
  - [CancelRoleChange](#cancelrolechange)
  - [BatchSetRoles](#batchsetroles)
  - [BatchProposeRoleChange](#batchproposerolechange)
  - [BatchApproveRoleChange](#batchapproverolechange)
  - [CreateRegistryClass](#createregistryclass)
  - [UpdateRegistryClassRoleAuthorization](#updateregistryclassroleauthorization)
  - [AssociateRegistryClass](#associateregistryclass)
  - [UpdateRegistryClassMaintainer](#updateregistryclassmaintainer)
  - [GovUpdateRegistryClassMaintainer](#govupdateregistryclassmaintainer)
  - [UpdateParams](#updateparams)


## RegisterNFT

A registry is initially created and assigned to an NFT using a `MsgRegisterNFT`.

It is expected to fail if:
* The NFT does not exist.
* The NFT is a Provenance Metadata Scope, and the `asset_class_id` is not the scope's specification id.
* The NFT is a Provenance Metadata Scope, and either id is not in canonical (lowercase) form.
* The NFT already has a registry. For a Provenance Metadata Scope, this includes an entry under a specification that the scope used to have.
* The NFT is a Provenance Metadata Scope, and the `signer` is neither the scope's value owner nor one of its required (non-optional) data owners.
* The NFT is not a Provenance Metadata Scope, and the `signer` is not the owner of the NFT.
* A `registry_class_id` is specified and any seeded role is omitted from that class's `role_authorizations`.
* A role would have more than one address while the entry's authorization policies read it with `ASSIGNMENT_CURRENT` (see [Single-address roles](#single-address-roles)).
* The msg is invalid.

### Single-address roles

`ASSIGNMENT_CURRENT` resolves exactly one address, so a policy that reads a role with it fails if the role has more than one address.
Any change that would leave a role with more than one address, while the policies that apply to the entry read that role with `ASSIGNMENT_CURRENT`, is rejected across all write paths.
Changing a registry class's policies or module params does not check existing entries, allowing recovery of entries already holding multiple addresses.


## Role authorization

A role change on a registry entry is authorized by the policy for that role:
* If `entry.registry_class_id` is set, the policy comes from that `RegistryClass`.
  Roles omitted from the class's `role_authorizations` are **denied** (fail closed; no NFT-owner fallback).
* If `entry.registry_class_id` is empty, the policy comes from governance-managed module `Params`, falling back to the NFT owner for any role with no policy in `Params`.

`MsgGrantRole`, `MsgRevokeRole`, `MsgSetRoles`, and `MsgBatchSetRoles` must be authorized by their `signer` alone.
Multi-party changes use `MsgProposeRoleChange` / `MsgApproveRoleChange` (or `MsgBatchProposeRoleChange` / `MsgBatchApproveRoleChange`).
Whenever a role change is authorized through a path containing `REGISTRY_CLASS_ROLE_MAINTAINER`, a non-blank `reason` is required.


## GrantRole

Adds addresses to an existing role on a registered NFT.
Fails if the entry does not exist, the `signer` alone does not satisfy the role's authorization, a `REGISTRY_CLASS_ROLE_MAINTAINER` path is used with a blank `reason`, an address already holds the role, or a single-address invariant is violated.


## RevokeRole

Removes addresses from an existing role on a registered NFT.
Fails if the entry does not exist, the `signer` alone does not satisfy the role's authorization, a `REGISTRY_CLASS_ROLE_MAINTAINER` path is used with a blank `reason`, or an address does not hold the role.


## UnregisterNFT

Deletes the entire registry entry (and any open pending role changes) for a key.

It is expected to fail if:
* The NFT does not yet have a registry.
* The entry has a registry class, and the `signer` is not that class's maintainer or `reason` is blank.
* The entry has no registry class, and the `signer` could not register the NFT (see [RegisterNFT](#registernft)).
* The msg is invalid.


## RegistryBulkUpdate

Creates or overwrites multiple registry entries in one message.

It is expected to fail if:
* An entry is new, and the `signer` could not register it with `MsgRegisterNFT` (or seeds a role omitted from the entry's registry class).
* An entry already exists, and the `signer` is not the owner of the NFT.
* An entry already exists, and the `signer` alone does not satisfy the authorization for a role it changes or removes (unchanged roles need no authorization; roles omitted from a registry class are denied; maintainer-authorized changes require a non-blank `reason`).
* An existing entry's registry class would be changed or removed, and the `signer` is not that class's maintainer or `reason` is blank.
* An entry is for a Provenance Metadata Scope whose specification id does not match `asset_class_id` (when new or when assigning a registry class).
* The legacy hardcoded authority addresses (`authority1` / `authority2`) bypass authorization **only** when neither the existing entry nor the incoming entry has a `registry_class_id`.
* An existing entry would be given a different registry class that omits any role the entry would hold, even if the update leaves that role unchanged.
* An entry violates a single-address role invariant or the msg is invalid.


## SetRoles

Atomically sets the desired address list for one or more roles on a registry entry (empty list clears the role).
Fails if the entry does not exist, the `signer` alone does not satisfy every affected role's policy, a maintainer path is used with a blank `reason`, or a single-address invariant is violated.


## ProposeRoleChange

Opens (or co-approves) a `PendingRoleChange` for one or more roles.
Applies immediately if the accumulated approvals satisfy every affected role's policy; otherwise persists with `expires_at = block_time + params.pending_change_expiry` (default 30 days / `720h`).
Concurrent pending changes on the same NFT are allowed when their affected roles are disjoint; any overlapping target role is rejected.

Since a pending change reserves its roles, the `signer` opening one must have existing authority over every targeted role.
That means the role's policy refers to the `signer` in some way other than as an address being assigned (`ASSIGNMENT_NEW*`), or, for a role with no policy on an entry without a registry class, the `signer` owns the NFT.
A change whose roles have no authority in common must be split into separate proposals.
A new holder can approve an open change with `MsgApproveRoleChange`, or by proposing the same change again.

If the signer is acting solely as `REGISTRY_CLASS_ROLE_MAINTAINER`, a non-blank `reason` is required upfront.


## ApproveRoleChange

Records a single-signer approval on an existing `PendingRoleChange` and applies it atomically once every affected role's policy is satisfied.
If the change has expired, removes it and reports `expired: true` without error.
If the approver is acting solely as `REGISTRY_CLASS_ROLE_MAINTAINER` (or the change applies through a maintainer path), a non-blank `reason` is required.
A maintainer path only applies with the maintainer's own `reason`. If another party's approval completes one before the maintainer has given a reason, the approval is recorded and the change stays pending; the maintainer can approve again to supply it.


## CancelRoleChange

Cancels an open `PendingRoleChange`.
Allowed for the original proposer (optional `reason`) or the entry's registry class maintainer (requires non-blank `reason`).


## BatchSetRoles

Atomically executes up to 40 `BatchRoleUpdateItem` entries using the exact authorization, `reason`, `memo`, and event semantics of `MsgSetRoles`.
All items succeed or the entire message fails.
The limit of 40 items, which applies to every batch message, keeps a full batch of multi-role changes under the 4,000,000 gas limit for a Tx.
Charges one `MsgBatchSetRoles` flat fee plus one `MsgSetRoles` fee per additional item.


## BatchProposeRoleChange

Atomically proposes up to 40 `BatchRoleUpdateItem` entries using the exact semantics of `MsgProposeRoleChange`, returning a `BatchProposeRoleChangeResult` (`key`, `change_id`, `applied`) per item.
Charges one `MsgBatchProposeRoleChange` flat fee plus one `MsgProposeRoleChange` fee per additional item.


## BatchApproveRoleChange

Atomically approves up to 40 unique `change_ids` using the exact semantics of `MsgApproveRoleChange`, returning a `BatchApproveRoleChangeResult` (`change_id`, `applied`, `expired`) per item.
Charges one `MsgBatchApproveRoleChange` flat fee plus one `MsgApproveRoleChange` fee per additional item.


## CreateRegistryClass

Creates a new `RegistryClass` defining asset-class-level `role_authorizations`.
The `signer` must match `maintainer`, `registry_class_id` must be unique, and policies must satisfy all structural and size limits (max 25 policies, 10 paths, 10 requirements, 10 selectors, 10 priority entries, 256-char descriptions, 8192 encoded bytes).


## UpdateRegistryClassRoleAuthorization

Replaces an existing registry class's `role_authorizations`.
Only the current `maintainer` may sign, and a non-blank `reason` is required.


## AssociateRegistryClass

Associates a `RegistryClass` with an existing registry entry without changing its roles.
Fails if the entry holds a role that the class omits, since the class would deny every later change to that role; clear those roles first.
Replacing an entry's existing registry class requires that class's maintainer and a non-blank `reason`.
Associating a class with a classless entry requires a signer eligible to register the NFT (optional `reason`).


## UpdateRegistryClassMaintainer

Transfers a registry class to a new maintainer.
Only the current maintainer may sign, `new_maintainer` must differ from the current maintainer, and a non-blank `reason` is required.


## GovUpdateRegistryClassMaintainer

Governance proposal endpoint to rotate a registry class's maintainer without the current maintainer's signature.


## UpdateParams

Governance proposal endpoint to update the module's `Params` (default role authorizations for classless entries and `pending_change_expiry`).
