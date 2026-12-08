* Allow a Provenance Metadata Scope's value owner or any of its required (non-optional) data owners,
  whatever their party role, to sign `MsgRegisterNFT` for the scope, to create a new entry for it with
  `MsgRegistryBulkUpdate`, and to associate a registry class with its entry via `MsgAssociateRegistryClass`
  when the entry has none. A CONTROLLER can no longer associate a registry class unless it also meets
  these requirements. Updating an existing entry with `MsgRegistryBulkUpdate` still requires the NFT owner.
