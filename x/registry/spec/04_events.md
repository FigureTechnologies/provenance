# Registry Events

The registry module emits several events for various actions.

---
<!-- TOC -->
  - [EventNFTRegistered](#eventnftregistered)
  - [EventRoleGranted](#eventrolegranted)
  - [EventRoleRevoked](#eventrolerevoked)
  - [EventNFTUnregistered](#eventnftunregistered)
  - [EventRegistryBulkUpdated](#eventregistrybulkupdated)
  - [EventRoleUpdated](#eventroleupdated)
  - [EventRoleChangeProposed](#eventrolechangeproposed)
  - [EventRoleChangeApproved](#eventrolechangeapproved)
  - [EventRoleChangeApplied](#eventrolechangeapplied)
  - [EventRoleChangeCancelled](#eventrolechangecancelled)
  - [EventRoleChangeExpired](#eventrolechangeexpired)
  - [EventRegistryClassCreated](#eventregistryclasscreated)
  - [EventRegistryClassUpdated](#eventregistryclassupdated)
  - [EventRegistryClassMaintainerUpdated](#eventregistryclassmaintainerupdated)
  - [EventRegistryClassAssociated](#eventregistryclassassociated)
  - [EventParamsUpdated](#eventparamsupdated)


## EventNFTRegistered

Any time a new registry is created, an `EventNFTRegistered` is emitted.

Event type: `provenance.registry.v1.EventNFTRegistered`

| Attribute Key  | Attribute Value                                    |
|----------------|----------------------------------------------------|
| nft_id         | The ID of the NFT the registry was just made for.  |
| asset_class_id | The ID of the asset class the NFT belongs to.      |


## EventRoleGranted

Any time a role is granted to an address for an NFT, an `EventRoleGranted` is emitted.
This includes registry creation and bulk operations.

Event type: `provenance.registry.v1.EventRoleGranted`

| Attribute Key  | Attribute Value                                            |
|----------------|------------------------------------------------------------|
| nft_id         | The ID of the NFT the registry was just made for.          |
| asset_class_id | The ID of the asset class the NFT belongs to.              |
| role           | The role that the addresses were granted.                  |
| addresses      | The addresses granted the role as a JSON array of strings. |


## EventRoleRevoked

Any time a role is revoked for an address on an NFT, an `EventRoleRevoked` is emitted.
This includes registry deletion and bulk operations.

Event type: `provenance.registry.v1.EventRoleRevoked`

| Attribute Key  | Attribute Value                                            |
|----------------|------------------------------------------------------------|
| nft_id         | The ID of the NFT the registry was just made for.          |
| asset_class_id | The ID of the asset class the NFT belongs to.              |
| role           | The role that the addresses were granted.                  |
| addresses      | The addresses granted the role as a JSON array of strings. |


## EventNFTUnregistered

Any time an existing registry is deleted, an `EventNFTUnregistered` is emitted.

Event type: `provenance.registry.v1.EventNFTUnregistered`

| Attribute Key  | Attribute Value                                    |
|----------------|----------------------------------------------------|
| nft_id         | The ID of the NFT the registry was just made for.  |
| asset_class_id | The ID of the asset class the NFT belongs to.      |


## EventRegistryBulkUpdated

During a bulk operation, if a registry is being updated, a `EventRegistryBulkUpdated` is emitted.
This is only emitted when the registry is being UPDATED, though.
When a registry is created during a bulk operation, an `EventNFTRegistered` is emitted instead.

Event type: `provenance.registry.v1.EventRegistryBulkUpdated`

| Attribute Key  | Attribute Value                                    |
|----------------|----------------------------------------------------|
| nft_id         | The ID of the NFT the registry was just made for.  |
| asset_class_id | The ID of the asset class the NFT belongs to.      |


## EventRoleUpdated

Any time a role change is applied by `MsgGrantRole`, `MsgRevokeRole`, `MsgSetRoles`, an applied pending role change,
or a `MsgRegistryBulkUpdate` of an existing entry, an `EventRoleUpdated` is emitted for each changed role. Creating
an entry, with `MsgRegisterNFT` or a bulk update, does not emit it. For a bulk update by an authority address, which
bypasses the authorization policies, `signers` may be empty.

Event type: `provenance.registry.v1.EventRoleUpdated`

| Attribute Key      | Attribute Value                                                                  |
|--------------------|----------------------------------------------------------------------------------|
| nft_id             | The ID of the NFT.                                                               |
| asset_class_id     | The ID of the asset class the NFT belongs to.                                    |
| registry_class_id  | The registry class governing the entry, or empty if it has none.                 |
| role               | The role that was updated.                                                       |
| addresses          | The role's addresses after the change, or empty if it was cleared.               |
| previous_addresses | The role's addresses before the change.                                          |
| signers            | The roles and addresses whose signatures authorized the change.                  |
| proposer           | The `signer` of the msg, or the proposer of the applied pending role change.     |


## EventRoleChangeProposed

When a pending role change is opened, an `EventRoleChangeProposed` is emitted.

Event type: `provenance.registry.v1.EventRoleChangeProposed`

| Attribute Key  | Attribute Value                               |
|----------------|-----------------------------------------------|
| nft_id         | The ID of the NFT.                            |
| asset_class_id | The ID of the asset class the NFT belongs to. |
| change_id      | The ID of the pending role change.            |
| proposer       | The address that proposed the change.         |


## EventRoleChangeApproved

When an approval is recorded on a pending role change, an `EventRoleChangeApproved` is emitted.

Event type: `provenance.registry.v1.EventRoleChangeApproved`

| Attribute Key | Attribute Value                    |
|---------------|------------------------------------|
| change_id     | The ID of the pending role change. |
| approver      | The address that approved it.      |


## EventRoleChangeApplied

When a pending role change has enough approvals and is applied, an `EventRoleChangeApplied` is emitted.

Event type: `provenance.registry.v1.EventRoleChangeApplied`

| Attribute Key  | Attribute Value                               |
|----------------|-----------------------------------------------|
| nft_id         | The ID of the NFT.                            |
| asset_class_id | The ID of the asset class the NFT belongs to. |
| change_id      | The ID of the pending role change.            |


## EventRoleChangeCancelled

When a pending role change is cancelled, an `EventRoleChangeCancelled` is emitted.

Event type: `provenance.registry.v1.EventRoleChangeCancelled`

| Attribute Key | Attribute Value                    |
|---------------|------------------------------------|
| change_id     | The ID of the pending role change. |
| cancelled_by  | The address that cancelled it.     |


## EventRoleChangeExpired

When an expired pending role change is removed, an `EventRoleChangeExpired` is emitted.

Event type: `provenance.registry.v1.EventRoleChangeExpired`

| Attribute Key | Attribute Value                    |
|---------------|------------------------------------|
| change_id     | The ID of the pending role change. |


## EventRegistryClassCreated

When a registry class is created, an `EventRegistryClassCreated` is emitted.

Event type: `provenance.registry.v1.EventRegistryClassCreated`

| Attribute Key     | Attribute Value                           |
|-------------------|-------------------------------------------|
| registry_class_id | The ID of the registry class.             |
| asset_class_id    | The asset class the registry class governs. |
| maintainer        | The class's maintainer.                   |


## EventRegistryClassUpdated

When a registry class's role authorization policies are replaced, an `EventRegistryClassUpdated` is emitted.

Event type: `provenance.registry.v1.EventRegistryClassUpdated`

| Attribute Key     | Attribute Value               |
|-------------------|-------------------------------|
| registry_class_id | The ID of the registry class. |
| maintainer        | The class's maintainer.       |


## EventRegistryClassMaintainerUpdated

When a registry class is transferred to a new maintainer, an `EventRegistryClassMaintainerUpdated` is emitted.

Event type: `provenance.registry.v1.EventRegistryClassMaintainerUpdated`

| Attribute Key       | Attribute Value                                  |
|---------------------|--------------------------------------------------|
| registry_class_id   | The ID of the registry class.                    |
| previous_maintainer | The address that was the maintainer.             |
| new_maintainer      | The address that is now the maintainer.          |


## EventRegistryClassAssociated

When `MsgAssociateRegistryClass` sets the registry class of an existing entry, an `EventRegistryClassAssociated` is
emitted.

Event type: `provenance.registry.v1.EventRegistryClassAssociated`

| Attribute Key              | Attribute Value                                         |
|----------------------------|---------------------------------------------------------|
| nft_id                     | The ID of the NFT.                                      |
| asset_class_id             | The ID of the asset class the NFT belongs to.           |
| registry_class_id          | The registry class now associated with the entry.       |
| previous_registry_class_id | The entry's previous registry class, or empty if none.  |


## EventParamsUpdated

When governance updates the module params, an `EventParamsUpdated` is emitted. It has no attributes.

Event type: `provenance.registry.v1.EventParamsUpdated`
