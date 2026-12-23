# Registry Concepts

The Registry module assigns participant roles to addresses associated with NFTs (Provenance Metadata Scopes or `x/nft` tokens) and enforces configurable on-chain authorization rules for every role change.

---
<!-- TOC -->
  - [Overview](#overview)
  - [Authorization Tiers](#authorization-tiers)
  - [Multi-Party Approvals](#multi-party-approvals)
  - [Auditability (`reason` and `memo`)](#auditability-reason-and-memo)
  - [Types](#types)
    - [RegistryRole](#registryrole)
    - [RegistryKey](#registrykey)
    - [RegistryEntry](#registryentry)
    - [RolesEntry](#rolesentry)
    - [RegistryClass](#registryclass)
    - [PendingRoleChange](#pendingrolechange)


## Overview

A registry entry maps a `(asset_class_id, nft_id)` key to a set of roles and addresses, optionally bound to a `RegistryClass`.
A registry entry is created with `MsgRegisterNFT` (or `MsgRegistryBulkUpdate`) and updated with `MsgGrantRole`, `MsgRevokeRole`, `MsgSetRoles`, `MsgProposeRoleChange` / `MsgApproveRoleChange`, or the batch variants `MsgBatchSetRoles`, `MsgBatchProposeRoleChange`, and `MsgBatchApproveRoleChange`.
To check whether an address holds a role for an NFT, use the `HasRole` query; to dry-run a desired role update against the active authorization policy, use `ValidateRoleChange`.

## Authorization Tiers

Role changes are authorized using a three-tier resolution order:
1. **Registry Class (highest priority):** If `entry.registry_class_id` is set, the referenced `RegistryClass.role_authorizations` governs every role on that entry.
   Roles omitted from the class's `role_authorizations` are denied (fail closed; no NFT-owner fallback), and cannot be seeded on new entries registered under that class.
2. **Module Params Defaults:** If `entry.registry_class_id` is empty, governance-managed `Params.role_authorizations` applies to roles it configures.
3. **Legacy NFT Owner Fallback:** For classless entries only, roles not configured in `Params` fall back to requiring the NFT owner's signature.

Policies support `registry_role`, `nft_role` (`NFT_ROLE_NFT_OWNER`), `role_priority` (ordered fallback chain, first existing role wins), and `registry_class_role` (`REGISTRY_CLASS_ROLE_MAINTAINER`, allowed in class policies only).
`ASSIGNMENT_CURRENT` / `ASSIGNMENT_NEW` enforce single-address uniqueness across all write paths.

## Multi-Party Approvals

Because cosmos transactions with single-signer messages remain compatible with `x/authz`, role changes requiring multiple independent parties use `MsgProposeRoleChange` and `MsgApproveRoleChange` (or `MsgBatchProposeRoleChange` / `MsgBatchApproveRoleChange`).
Approvals accumulate on a deterministic `PendingRoleChange` record until every affected role's policy is satisfied, then apply atomically.
Concurrent pending changes on the same NFT are permitted when they target disjoint roles; overlapping target roles are rejected.
Because an open change reserves its roles, only an account with existing authority over **every** targeted role can open one (see [ProposeRoleChange](03_messages.md#proposerolechange)).
Being named as a role's new holder is not enough to open a change, though the new holder can still approve one.
By default, pending changes expire after 30 days (`DefaultPendingChangeExpiry = 720h`) and are pruned in `BeginBlock`.

## Auditability (`reason` and `memo`)

Every `x/registry` transaction message accepts an audit `reason` (max 512 bytes; plain reference or cryptographic hash/checksum) and an optional cross-reference `memo` (max 256 bytes, e.g., to correlate async role updates with a settlement transaction), both emitted on the corresponding events.
A non-blank `reason` is enforced on-chain for every maintainer-privileged operation: `MsgUpdateRegistryClassRoleAuthorization`, `MsgUpdateRegistryClassMaintainer`, maintainer `MsgUnregisterNFT` on class-governed entries, maintainer class replacement on `MsgAssociateRegistryClass` / `MsgRegistryBulkUpdate`, maintainer override on `MsgCancelRoleChange`, and any role update authorized through `REGISTRY_CLASS_ROLE_MAINTAINER`.
A pending role change records the maintainer's reason separately from everyone else's, so no other party can replace it or supply it for the maintainer.
A role update authorized through `REGISTRY_CLASS_ROLE_MAINTAINER` always reports the maintainer's own reason; other updates report the first non-blank reason given.

## Types

### RegistryRole

Defines the static set of participant roles (`SERVICER`, `SUBSERVICER`, `CONTROLLER`, `CUSTODIAN`, `BORROWER`, `ORIGINATOR`, `LIEN_OWNER`, `SECURED_PARTY_FOR_LIEN`, `SECURED_PARTY_FOR_ENOTE`, `PLEDGEE`).

### RegistryKey

Uniquely identifies a registry entry by `asset_class_id` (Scope Specification address or `x/nft` class ID) and `nft_id` (Scope address or `x/nft` token ID).
For a new entry for a Provenance Metadata Scope, `asset_class_id` must be the scope's own `SpecificationId`, and both ids must be in canonical (lowercase) form.

A scope can have only one registry entry.
If the scope's specification later changes, its existing entry stays in force under the original key, and the scope cannot be registered under its new specification until that entry is unregistered.

### RegistryEntry

Stores a `RegistryKey`, its `RolesEntry` list, and an optional `registry_class_id`.

### RolesEntry

Maps a `RegistryRole` to its assigned Bech32 addresses.

### RegistryClass

Defines asset-class-level `role_authorizations` managed by a rotatable `maintainer` address (rotated by the current maintainer via `MsgUpdateRegistryClassMaintainer` or by governance via `MsgGovUpdateRegistryClassMaintainer`).

### PendingRoleChange

Stores an in-flight multi-party role update batch (`id`, `key`, `role_updates`, `proposer`, `approvals`, `expires_at`, `reason`, `memo`, `maintainer_reason`, `maintainer_reason_by`).
`maintainer_reason` only counts while `maintainer_reason_by` is still the registry class's maintainer, so a new maintainer has to give its own.
