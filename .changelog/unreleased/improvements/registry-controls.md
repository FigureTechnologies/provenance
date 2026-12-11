* Add `MsgAssociateRegistryClass` to the registry module, allowing an existing legacy registry
  entry to be upgraded to use a registry class without modifying roles. For a Provenance Metadata
  Scope, the signer must be the scope's value owner or any of its required (non-optional) data owners,
  whatever their party role; for other NFTs, the signer must own the NFT. Replacing an entry's existing
  registry class requires that class's maintainer instead.
* Allow a Provenance Metadata Scope's value owner or any of its required (non-optional) data owners,
  whatever their party role, to sign `MsgRegisterNFT` for the scope, and to create a new entry for it with
  `MsgRegistryBulkUpdate`. Updating an existing entry with `MsgRegistryBulkUpdate` still requires the NFT owner.
* Add the `REGISTRY_CLASS_ROLE_MAINTAINER` registry class role selector so a registry class can opt role
  policies into an authorization path satisfied by the class maintainer. The class maintainer may also
  cancel pending role changes on entries associated with the class.
* Require the registry class maintainer to sign `MsgUnregisterNFT` for a registry entry that has a
  registry class. An entry without a registry class can be unregistered by the parties that can register
  it: for a Provenance Metadata Scope, its value owner or any required data owner, and otherwise the NFT
  owner, whether or not it has a CONTROLLER. `MsgRegistryBulkUpdate` likewise requires the maintainer to change or remove
  an existing entry's registry class, except for the authority addresses.
* Require a new registry entry for a Provenance Metadata Scope to use the scope's specification id as its asset
  class id, so the same scope cannot be registered again under another asset class. A registry class also
  cannot be associated with an existing entry that does not meet this requirement, whether through
  `MsgAssociateRegistryClass` or `MsgRegistryBulkUpdate`.
* Reject registry changes that would leave more than one address in a role that the entry's authorization
  policies read with `ASSIGNMENT_CURRENT`, since no role change that reads that role could ever be authorized
  again. Also reject proposing a role change that no set of approvals could authorize, and report an error
  when approving a pending role change that can no longer be applied.
* Index registry pending role changes by expiration and remove expired changes in the registry
  module's `BeginBlock`, emitting `EventRoleChangeExpired` for each. Approving an expired change that
  has not been pruned yet removes it without failing the transaction (reported via
  `MsgApproveRoleChangeResponse.expired` and `EventRoleChangeExpired`), and proposing the same role
  updates as an expired change replaces it with a new pending change.
* Limit the size of registry role authorization policies: at most 25 policies, 10 authorization paths
  per policy, 10 signature requirements per path, 10 role selectors per requirement, 10 role priority
  entries, 256-character path descriptions, and 8192 bytes per encoded registry class.
  `MsgRegistryBulkUpdate` now resolves each registry class's policies once per message.
* Evaluate each registry role assignment's `*_ANY` / `*_ALL` address condition before combining roles
  with the signature requirement type.
* Validate registry pending role changes in genesis: each change must be well-formed with an id that
  matches its key and role updates, ids must be unique, and each change must target a registry entry
  in genesis that has no other pending change.
* Add `proposer` to the registry module's `EventRoleUpdated`. For changes applied via the propose/approve
  flow it is the `MsgProposeRoleChange` signer; for `MsgGrantRole`, `MsgRevokeRole`, and `MsgSetRoles` it is
  the message signer. When executed via authz, it is the granter rather than the grantee.
* Reject a registry entry that lists the same role more than once, in `MsgRegisterNFT`, `MsgRegistryBulkUpdate`,
  and genesis, and treat addresses that differ only in case as duplicates. Allow a registry entry with no roles in
  genesis, since revoking or clearing every role leaves one, and reject duplicate registry entries in genesis.
* Reject a `registry_role` used with a `NEW*` assignment in the policy for a different role, since it would
  resolve the addresses being assigned to the policy's role. Reject a missing role priority entry instead of
  panicking, and fail closed on missing parts of a policy in the authorization engine.
* Index registry pending role changes by registry entry, so proposing a role change and unregistering an entry no
  longer read every pending change. Keep the expiration index free of stale entries, and clamp expirations beyond
  the year 2262 instead of letting them wrap around.
* Let a role in a `REQUIRED_ANY` or `REQUIRED_ANY_IF_SET` requirement that cannot be resolved be outweighed by
  another role in the requirement that signed.
* Skip authorization for roles that a `MsgRegistryBulkUpdate` leaves unchanged.
* Emit `EventRegistryClassAssociated` from `MsgAssociateRegistryClass`.
* Read `provenanced tx registry bulk-update` entries as proto-JSON so `registry_class_id` is not dropped, add
  the `set-roles`, `cancel-role-change`, and `associate-registry-class` commands, and add `--registry-class-id`
  to `register-nft`.
* Report every failed signature requirement of a registry authorization path in its error, rather than only
  the first.
* Emit `EventRoleUpdated` from `MsgRegistryBulkUpdate` for each role it changes or removes on an existing registry
  entry.
* Prune at most 1,000 expired registry pending role changes per block; any remaining are pruned in later blocks.
