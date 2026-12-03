* Require the registry class maintainer to sign `MsgUnregisterNFT` for a registry entry that has a
  registry class. Entries without a registry class still require a CONTROLLER, or the NFT owner when
  no CONTROLLER is set. `MsgRegistryBulkUpdate` likewise requires the maintainer to change or remove
  an existing entry's registry class, except for the authority addresses.
