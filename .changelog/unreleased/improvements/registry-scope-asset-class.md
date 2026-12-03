* Require a new registry entry for a Provenance Metadata Scope to use the scope's specification id as its asset
  class id, so the same scope cannot be registered again under another asset class. A registry class also
  cannot be associated with an existing entry that does not meet this requirement, whether through
  `MsgAssociateRegistryClass` or `MsgRegistryBulkUpdate`.
