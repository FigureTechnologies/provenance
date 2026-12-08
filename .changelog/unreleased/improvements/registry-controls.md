* Require the registry class maintainer to sign `MsgUnregisterNFT` for a registry entry that has a
  registry class. Entries without a registry class still require a CONTROLLER, or the NFT owner when
  no CONTROLLER is set. `MsgRegistryBulkUpdate` likewise requires the maintainer to change or remove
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
  has not been pruned yet is rejected, and proposing the same role updates as one replaces it with a
  new pending change.
* Limit the size of registry role authorization policies: at most 25 policies, 10 authorization paths
  per policy, 10 signature requirements per path, 10 role selectors per requirement, 10 role priority
  entries, 256-character path descriptions, and 8192 bytes per encoded registry class.
  `MsgRegistryBulkUpdate` now resolves each registry class's policies once per message.
