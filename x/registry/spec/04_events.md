# Registry Events

The registry module emits typed protobuf events for all lifecycle, authorization, and administrative actions.
All lifecycle and administrative events (except `EventRoleGranted`, `EventRoleRevoked`, `EventRoleChangeExpired`, and `EventRoleChangeSuperseded`) carry `reason` (audit reason or hash/checksum) and `memo` (optional cross-reference memo).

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
  - [EventRoleChangeSuperseded](#eventrolechangesuperseded)
  - [EventRegistryClassCreated](#eventregistryclasscreated)
  - [EventRegistryClassUpdated](#eventregistryclassupdated)
  - [EventRegistryClassMaintainerUpdated](#eventregistryclassmaintainerupdated)
  - [EventRegistryClassAssociated](#eventregistryclassassociated)
  - [EventParamsUpdated](#eventparamsupdated)


## EventNFTRegistered

Emitted when a new registry entry is created (`MsgRegisterNFT` or new-entry `MsgRegistryBulkUpdate`).

Event type: `provenance.registry.v1.EventNFTRegistered`

| Attribute Key  | Attribute Value                                    |
|----------------|----------------------------------------------------|
| nft_id         | The ID of the NFT the registry was created for.    |
| asset_class_id | The ID of the asset class the NFT belongs to.      |
| reason         | Optional audit reason (or hash/checksum).          |
| memo           | Optional cross-reference memo.                     |


## EventRoleGranted

Emitted whenever addresses are granted a role.

Event type: `provenance.registry.v1.EventRoleGranted`

| Attribute Key  | Attribute Value                                            |
|----------------|------------------------------------------------------------|
| nft_id         | The ID of the NFT.                                         |
| asset_class_id | The ID of the asset class the NFT belongs to.              |
| role           | The role that was granted.                                 |
| addresses      | The addresses granted the role as a JSON array of strings. |


## EventRoleRevoked

Emitted whenever addresses are revoked from a role.

Event type: `provenance.registry.v1.EventRoleRevoked`

| Attribute Key  | Attribute Value                                            |
|----------------|------------------------------------------------------------|
| nft_id         | The ID of the NFT.                                         |
| asset_class_id | The ID of the asset class the NFT belongs to.              |
| role           | The role that was revoked.                                 |
| addresses      | The addresses revoked from the role as a JSON array.       |


## EventNFTUnregistered

Emitted when a registry entry is deleted.

Event type: `provenance.registry.v1.EventNFTUnregistered`

| Attribute Key  | Attribute Value                                                           |
|----------------|---------------------------------------------------------------------------|
| nft_id         | The ID of the NFT.                                                        |
| asset_class_id | The ID of the asset class the NFT belongs to.                             |
| reason         | Audit reason (required non-blank for maintainer unregister on class entry). |
| memo           | Optional cross-reference memo.                                            |
| signer         | The address that unregistered the NFT.                                    |


## EventRegistryBulkUpdated

Emitted when `MsgRegistryBulkUpdate` updates an existing entry.

Event type: `provenance.registry.v1.EventRegistryBulkUpdated`

| Attribute Key  | Attribute Value                               |
|----------------|-----------------------------------------------|
| nft_id         | The ID of the NFT.                            |
| asset_class_id | The ID of the asset class the NFT belongs to. |
| reason         | Audit reason (or hash/checksum).              |
| memo           | Optional cross-reference memo.                |


## EventRoleUpdated

Emitted for each changed role across `MsgGrantRole`, `MsgRevokeRole`, `MsgSetRoles`, `MsgBatchSetRoles`, applied pending changes (`Propose`/`Approve` and batch variants), and existing-entry `MsgRegistryBulkUpdate`.

Event type: `provenance.registry.v1.EventRoleUpdated`

| Attribute Key      | Attribute Value                                                                  |
|--------------------|----------------------------------------------------------------------------------|
| nft_id             | The ID of the NFT.                                                               |
| asset_class_id     | The ID of the asset class the NFT belongs to.                                    |
| registry_class_id  | The registry class governing the entry, or empty if it has none.                 |
| role               | The role that was updated.                                                       |
| addresses          | The role's addresses after the change, or empty if cleared.                      |
| previous_addresses | The role's addresses before the change.                                          |
| signers            | The roles and addresses whose signatures authorized the change.                  |
| proposer           | The `signer` of the msg, or the proposer of the applied pending role change.     |
| reason             | Audit reason. When authorized via `REGISTRY_CLASS_ROLE_MAINTAINER`, the maintainer's own reason (never blank). |
| memo               | Optional cross-reference memo (e.g., settlement tx reference).                   |


## EventRoleChangeProposed

Emitted when a pending role change is opened.

Event type: `provenance.registry.v1.EventRoleChangeProposed`

| Attribute Key  | Attribute Value                               |
|----------------|-----------------------------------------------|
| nft_id         | The ID of the NFT.                            |
| asset_class_id | The ID of the asset class the NFT belongs to. |
| change_id      | The deterministic SHA-256 change id.          |
| proposer       | The address that proposed the change.         |
| reason         | Audit reason attached to the proposal.        |
| memo           | Optional cross-reference memo.                |


## EventRoleChangeApproved

Emitted when an eligible approval is recorded on a pending role change.

Event type: `provenance.registry.v1.EventRoleChangeApproved`

| Attribute Key | Attribute Value                                |
|---------------|------------------------------------------------|
| change_id     | The ID of the pending role change.             |
| approver      | The address that approved it.                  |
| reason        | Audit reason supplied on the approval message. |
| memo          | Optional cross-reference memo.                 |


## EventRoleChangeApplied

Emitted when a pending role change satisfies all policies and is applied atomically.

Event type: `provenance.registry.v1.EventRoleChangeApplied`

| Attribute Key  | Attribute Value                               |
|----------------|-----------------------------------------------|
| nft_id         | The ID of the NFT.                            |
| asset_class_id | The ID of the asset class the NFT belongs to. |
| change_id      | The ID of the pending role change.            |
| reason         | The maintainer's reason if its authority was used, otherwise the first non-blank reason given. |
| memo           | Optional cross-reference memo.                |


## EventRoleChangeCancelled

Emitted when a pending role change is cancelled.

Event type: `provenance.registry.v1.EventRoleChangeCancelled`

| Attribute Key | Attribute Value                                                            |
|---------------|----------------------------------------------------------------------------|
| change_id     | The ID of the pending role change.                                         |
| cancelled_by  | The address that cancelled it.                                             |
| reason        | Audit reason (required non-blank when cancelled by the class maintainer).  |
| memo          | Optional cross-reference memo.                                             |


## EventRoleChangeExpired

Emitted when an expired pending role change is removed from state.

Event type: `provenance.registry.v1.EventRoleChangeExpired`

| Attribute Key | Attribute Value                    |
|---------------|------------------------------------|
| change_id     | The ID of the pending role change. |


## EventRoleChangeSuperseded

Emitted when a pending role change is removed from state because the holders of its roles are different than when it was opened.
It is emitted when someone approves or proposes the change again, not when the roles change.

Event type: `provenance.registry.v1.EventRoleChangeSuperseded`

| Attribute Key | Attribute Value                    |
|---------------|------------------------------------|
| change_id     | The ID of the pending role change. |


## EventRegistryClassCreated

Emitted when a registry class is created.

Event type: `provenance.registry.v1.EventRegistryClassCreated`

| Attribute Key     | Attribute Value                           |
|-------------------|-------------------------------------------|
| registry_class_id | The ID of the registry class.             |
| asset_class_id    | The asset class the registry class governs. |
| maintainer        | The class's maintainer.                   |
| reason            | Optional audit reason.                    |
| memo              | Optional cross-reference memo.            |


## EventRegistryClassUpdated

Emitted when a registry class's authorization rules are replaced.

Event type: `provenance.registry.v1.EventRegistryClassUpdated`

| Attribute Key     | Attribute Value                                 |
|-------------------|-------------------------------------------------|
| registry_class_id | The ID of the registry class.                   |
| maintainer        | The class's maintainer.                         |
| reason            | Required non-blank audit reason (or hash).      |
| memo              | Optional cross-reference memo.                  |


## EventRegistryClassMaintainerUpdated

Emitted when a registry class is transferred to a new maintainer.

Event type: `provenance.registry.v1.EventRegistryClassMaintainerUpdated`

| Attribute Key       | Attribute Value                                                             |
|---------------------|-----------------------------------------------------------------------------|
| registry_class_id   | The ID of the registry class.                                               |
| previous_maintainer | The address that was the maintainer.                                        |
| new_maintainer      | The address that is now the maintainer.                                     |
| reason              | Audit reason (required non-blank for maintainer-signed rotation).           |
| memo                | Optional cross-reference memo.                                              |


## EventRegistryClassAssociated

Emitted when an existing entry's registry class is set or replaced by `MsgAssociateRegistryClass`, or is set, replaced, or removed by `MsgRegistryBulkUpdate`.

Event type: `provenance.registry.v1.EventRegistryClassAssociated`

| Attribute Key              | Attribute Value                                                           |
|----------------------------|---------------------------------------------------------------------------|
| nft_id                     | The ID of the NFT.                                                        |
| asset_class_id             | The ID of the asset class the NFT belongs to.                             |
| registry_class_id          | The registry class now associated with the entry, or empty if removed.    |
| previous_registry_class_id | The entry's previous registry class, or empty if none.                    |
| reason                     | Audit reason (required non-blank when replacing an existing class).       |
| memo                       | Optional cross-reference memo.                                            |
| signer                     | The address that changed the entry's registry class.                      |


## EventParamsUpdated

Emitted when governance updates the module params.

Event type: `provenance.registry.v1.EventParamsUpdated`

| Attribute Key | Attribute Value                |
|---------------|--------------------------------|
| reason        | Optional audit reason.         |
| memo          | Optional cross-reference memo. |
