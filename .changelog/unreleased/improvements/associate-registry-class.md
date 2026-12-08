* Add `MsgAssociateRegistryClass` to the registry module, allowing an existing legacy registry
  entry to be upgraded to use a registry class without modifying roles. For a Provenance Metadata
  Scope, the signer must be the scope's value owner or any of its required data owners; for other
  NFTs, the signer must own the NFT. Replacing an entry's existing registry class requires that
  class's maintainer instead.
