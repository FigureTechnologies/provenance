* Limit the size of registry role authorization policies: at most 25 policies, 10 authorization paths
  per policy, 10 signature requirements per path, 10 role selectors per requirement, 10 role priority
  entries, 256-character path descriptions, and 8192 bytes per encoded registry class.
  `MsgRegistryBulkUpdate` now resolves each registry class's policies once per message.
