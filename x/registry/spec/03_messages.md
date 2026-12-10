# Registry Messages

The `x/registry` module has several `Msg` endpoints.

---
<!-- TOC 2 2 -->
  - [RegisterNFT](#registernft)
  - [GrantRole](#grantrole)
  - [RevokeRole](#revokerole)
  - [UnregisterNFT](#unregisternft)
  - [RegistryBulkUpdate](#registrybulkupdate)
  - [SetRoles](#setroles)
  - [ProposeRoleChange](#proposerolechange)
  - [ApproveRoleChange](#approverolechange)
  - [CancelRoleChange](#cancelrolechange)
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
* The NFT already has a registry.
* The NFT is a Provenance Metadata Scope, and the `signer` is neither the scope's value owner nor one of its
  required (non-optional) data owners. Any party role is accepted.
* The NFT is not a Provenance Metadata Scope, and the `signer` is not the owner of the NFT.
* A role would have more than one address while the entry's authorization policies read it with `ASSIGNMENT_CURRENT` (see [Single-address roles](#single-address-roles)).
* The msg is invalid.

### Single-address roles

`ASSIGNMENT_CURRENT` resolves exactly one address, so a policy that reads a role with it fails if the role
has more than one address. Any change that would leave a role with more than one address, while the policies
that apply to the entry (its registry class's, or the module params' if it has none) read that role with
`ASSIGNMENT_CURRENT`, is rejected. This applies to `MsgRegisterNFT`, `MsgGrantRole`, `MsgSetRoles`,
`MsgProposeRoleChange`, `MsgApproveRoleChange`, `MsgAssociateRegistryClass`, and `MsgRegistryBulkUpdate`,
including bulk updates by the authority addresses.

Changing a registry class's policies or the module params does not check existing entries. That is how an entry
already holding several addresses in such a role can be recovered.

### MsgRegisterNFT

+++ https://github.com/provenance-io/provenance/blob/v1.26.0/proto/provenance/registry/v1/tx.proto#L39-L55

See also: [RegistryKey](01_concepts.md#registrykey), [RolesEntry](01_concepts.md#rolesentry).

### MsgRegisterNFTResponse

+++ https://github.com/provenance-io/provenance/blob/v1.26.0/proto/provenance/registry/v1/tx.proto#L57-L59


## Role authorization

A role change on a registry entry is authorized by the policy for that role. The policy comes from the entry's
registry class if it has one, or from the module params otherwise. A role with no policy falls back to requiring
the NFT owner. A role whose addresses are unchanged needs no authorization.

`MsgGrantRole`, `MsgRevokeRole`, and `MsgSetRoles` must be authorized by their `signer` alone. Changes that need
several parties to approve go through `MsgProposeRoleChange` and `MsgApproveRoleChange`.


## GrantRole

After the registry has been created for an NFT, roles can be added using a `MsgGrantRole`.

It is expected to fail if:
* The NFT does not yet have a registry.
* The `signer` alone does not satisfy the role's authorization (see [Role authorization](#role-authorization)).
* A provided address already has the provided role.
* The role would have more than one address while it must have only one (see [Single-address roles](#single-address-roles)).
* The msg is invalid.

### MsgGrantRole

+++ https://github.com/provenance-io/provenance/blob/v1.26.0/proto/provenance/registry/v1/tx.proto#L61-L81

See also: [RegistryKey](01_concepts.md#registrykey), [RegistryRole](01_concepts.md#registryrole).

### MsgGrantRoleResponse

+++ https://github.com/provenance-io/provenance/blob/v1.26.0/proto/provenance/registry/v1/tx.proto#L83-L85


## RevokeRole

After the registry has been created for an NFT, roles can be removed using a `MsgRevokeRole`.

It is expected to fail if:
* The NFT does not yet have a registry.
* The `signer` alone does not satisfy the role's authorization (see [Role authorization](#role-authorization)).
* A provided address does not have the provided role.
* The msg is invalid.

### MsgRevokeRole

+++ https://github.com/provenance-io/provenance/blob/v1.26.0/proto/provenance/registry/v1/tx.proto#L87-L107

See also: [RegistryKey](01_concepts.md#registrykey), [RegistryRole](01_concepts.md#registryrole).

### MsgRevokeRoleResponse

+++ https://github.com/provenance-io/provenance/blob/v1.26.0/proto/provenance/registry/v1/tx.proto#L109-L111


## UnregisterNFT

A registry can be deleted using a `MsgUnregisterNFT`.

It is expected to fail if:
* The NFT does not yet have a registry.
* The registry entry has a registry class, and the `signer` is not that class's maintainer.
* The registry entry has no registry class but has a `CONTROLLER`, and the `signer` is not one of the controllers.
* The registry entry has neither a registry class nor a `CONTROLLER`, and the `signer` is not the owner of the NFT.
* The msg is invalid.

### MsgUnregisterNFT

+++ https://github.com/provenance-io/provenance/blob/v1.26.0/proto/provenance/registry/v1/tx.proto#L113-L125

See also: [RegistryKey](01_concepts.md#registrykey).

### MsgUnregisterNFTResponse

+++ https://github.com/provenance-io/provenance/blob/v1.26.0/proto/provenance/registry/v1/tx.proto#L127-L129


## RegistryBulkUpdate

Multiple registries can be created or updated at once using a `MsgRegistryBulkUpdate`.
This action will overwrite any existing registry entry to the one provided.

It is expected to fail if:
* An entry is new, and the `signer` could not register it with a `MsgRegisterNFT` (see [RegisterNFT](#registernft)).
* An entry already exists, and the `signer` is not the owner of the NFT.
* An entry already exists, and the `signer` alone does not satisfy the authorization for a role it changes or
  removes (see [Role authorization](#role-authorization)). This doesn't apply to the authority addresses.
* An entry is for a Provenance Metadata Scope whose specification id is not its `asset_class_id`, and the entry
  is new or is being given a registry class it doesn't already have.
* An existing entry's registry class would be changed or removed, and the `signer` is not that class's maintainer.
  This doesn't apply to the authority addresses.
* An entry would have more than one address in a role that must have only one (see [Single-address roles](#single-address-roles)).
* The msg is invalid.

### MsgRegistryBulkUpdate

+++ https://github.com/provenance-io/provenance/blob/v1.26.0/proto/provenance/registry/v1/tx.proto#L131-L143

See also: [RegistryEntry](01_concepts.md#registryentry).

### MsgRegistryBulkUpdateResponse

+++ https://github.com/provenance-io/provenance/blob/v1.26.0/proto/provenance/registry/v1/tx.proto#L145-L147


## SetRoles

The complete address lists of one or more roles can be set at once using a `MsgSetRoles`. An empty address list
clears the role.

It is expected to fail if:
* The NFT does not yet have a registry.
* The `signer` alone does not satisfy the authorization for every role in the msg (see
  [Role authorization](#role-authorization)).
* A role would have more than one address while it must have only one (see [Single-address roles](#single-address-roles)).
* The msg is invalid, including a role that appears more than once.


## ProposeRoleChange

A change to one or more roles that needs several parties to approve is opened with a `MsgProposeRoleChange`. The
proposal is the `signer`'s approval. The change is applied as soon as the approvals satisfy the authorization for
every role in it, and otherwise stays pending until it is approved, cancelled, or expires. An entry can have at most
one pending change.

It is expected to fail if:
* The NFT does not yet have a registry.
* The entry already has a different pending change.
* The `signer` is not a party whose approval any affected role's authorization could use.
* No set of approvals could ever authorize the change, or it would leave more than one address in a role that must
  have only one (see [Single-address roles](#single-address-roles)).
* The msg is invalid.


## ApproveRoleChange

A pending role change is approved with a `MsgApproveRoleChange`, which applies it once the approvals satisfy every
affected role's authorization. An approval from a party whose approval no affected role could use is ignored. If the
change has expired, it is removed instead, and the response reports that it expired.

It is expected to fail if:
* The pending change does not exist.
* The entry has changed since the proposal so that the change can no longer be applied. Cancel it and propose a new
  one.
* The msg is invalid.


## CancelRoleChange

A pending role change is cancelled with a `MsgCancelRoleChange`.

It is expected to fail if:
* The pending change does not exist.
* The `signer` is neither the change's proposer nor the maintainer of the entry's registry class.
* The msg is invalid.


## CreateRegistryClass

A registry class, which defines the role authorization policies for the entries that use it, is created with a
`MsgCreateRegistryClass`. Anyone can create a class for any asset class; it only governs the entries that are
registered under it or associated with it.

It is expected to fail if:
* A registry class with the same id already exists.
* The `signer` is not the `maintainer`.
* The role authorization policies are invalid, for example a `registry_role` used with a `NEW*` assignment in the
  policy for a different role, or a policy that is too large.
* The msg is invalid.


## UpdateRegistryClassRoleAuthorization

A registry class's role authorization policies are replaced with a `MsgUpdateRegistryClassRoleAuthorization`.
Existing entries are not checked against the new policies.

It is expected to fail if:
* The registry class does not exist.
* The `signer` is not the class's maintainer.
* The role authorization policies are invalid.
* The msg is invalid.


## AssociateRegistryClass

A registry class is associated with an existing registry entry, without changing its roles, using a
`MsgAssociateRegistryClass`. An entry without a registry class can be associated by the same parties that can
register it with a `MsgRegisterNFT`, so the value owner or any required data owner of a scope can move a legacy
entry onto a class that they maintain. Associating a class replaces the module params as the source of the entry's
policies, and makes the class maintainer the only party that can unregister the entry, even if the entry has a
`CONTROLLER`.

It is expected to fail if:
* The NFT does not yet have a registry.
* The entry has a different registry class, and the `signer` is not that class's maintainer.
* The entry has no registry class, and the `signer` could not register the NFT (see [RegisterNFT](#registernft)).
* The registry class does not exist or is for a different asset class.
* The NFT is a Provenance Metadata Scope, and the entry's `asset_class_id` is not the scope's specification id.
* The entry has more than one address in a role that the class's policies require to have only one (see
  [Single-address roles](#single-address-roles)).
* The msg is invalid.


## UpdateRegistryClassMaintainer

A registry class can be transferred to a new maintainer using a `MsgUpdateRegistryClassMaintainer`.
The `signer` must be the current maintainer. The `new_maintainer` does not sign, so make sure it is an address
that can sign for the class.

It is expected to fail if:
* The registry class does not exist.
* The `signer` is not the class's maintainer.
* The `new_maintainer` is the current maintainer.
* The msg is invalid.


## GovUpdateRegistryClassMaintainer

A registry class can be transferred to a new maintainer by governance using a
`MsgGovUpdateRegistryClassMaintainer`, without the current maintainer's signature. This allows a class to be
recovered when its maintainer's key is lost or compromised.

It is expected to fail if:
* The `authority` is not the governance module account address.
* The registry class does not exist.
* The `new_maintainer` is the current maintainer.
* The msg is invalid.


## UpdateParams

The module params, including the default role authorization policies for entries without a registry class, are
updated by governance with a `MsgUpdateParams`. Existing entries are not checked against the new policies.

It is expected to fail if:
* The `authority` is not the governance module account address.
* The params are invalid.
* The msg is invalid.
