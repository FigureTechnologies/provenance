# Registry Messages

The `x/registry` module has several `Msg` endpoints.

---
<!-- TOC 2 2 -->
  - [RegisterNFT](#registernft)
  - [GrantRole](#grantrole)
  - [RevokeRole](#revokerole)
  - [UnregisterNFT](#unregisternft)
  - [RegistryBulkUpdate](#registrybulkupdate)
  - [UpdateRegistryClassMaintainer](#updateregistryclassmaintainer)
  - [GovUpdateRegistryClassMaintainer](#govupdateregistryclassmaintainer)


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


## GrantRole

After the registry has been created for an NFT, roles can be added using a `MsgGrantRole`.

It is expected to fail if:
* The NFT does not yet have a registry.
* The `signer` is not the owner of the NFT.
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
* The `signer` is not the owner of the NFT.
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
