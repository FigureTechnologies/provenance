# Registry State

The `x/registry` module uses `cosmossdk.io/collections` key/value prefixes to store registry data in state.

## Registry Entry (`0x01`)

Each registry entry is stored by `(asset_class_id, nft_id)`.

```
0x01 | <asset_class_id> | 0x00 | <nft_id> -> protobuf(RegistryEntry)
```

## Pending Role Change (`0x02`)

Open multi-party role-change proposals are keyed by their deterministic SHA-256 `change_id`.

```
0x02 | <change_id> -> protobuf(PendingRoleChange)
```

## Registry Class (`0x03`)

Registry classes are keyed by their unique `registry_class_id`.

```
0x03 | <registry_class_id> -> protobuf(RegistryClass)
```

## Module Params (`0x04`)

Governance-managed module parameters (default role authorizations for classless entries and `pending_change_expiry`, defaulting to 30 days / `720h`) are stored as a singleton item.

```
0x04 -> protobuf(Params)
```

## Pending Role Change Expiration Index (`0x05`)

Pending changes with a non-zero `expires_at` are indexed by clamped Unix-nanosecond expiration timestamp and `change_id` so `BeginBlock` prunes expired changes in O(expired) time (capped at 1,000 per block).

```
0x05 | <int64(expires_at_unix_nano)> | <change_id> -> empty
```

## Pending Role Changes By Entry Index (`0x06`)

Pending changes are secondarily indexed by `((asset_class_id, nft_id), change_id)` so per-entry lookups during `UnregisterNFT` and filtered `PendingRoleChanges` queries run in O(pending-for-entry) time.

```
0x06 | <asset_class_id> | 0x00 | <nft_id> | <change_id> -> empty
```

## Scope Entry Index (`0x07`)

The registry key of each registered Provenance Metadata Scope is indexed by the scope's metadata address, so that a scope can only have one entry.
The index is not part of genesis; it is rebuilt from the registry entries on import, and was first built by the module's version 1 to 2 migration.
If older state has several entries for one scope, all are kept, and the one keyed by the scope's current specification (or else the first in key order) is indexed.

```
0x07 | <scope metadata address> -> protobuf(RegistryKey)
```

## Registration Count (`0x08`)

Unregistering an entry removes at most 50 of its pending changes, so that its cost is bounded however many are open.
If there are more, this count is increased for the registry key. The count is part of each pending change's `base_hash`, so the remaining changes cannot be applied if the NFT is registered again. They are removed when they expire.
The count is not part of genesis, since superseded changes are not exported.

```
0x08 | <asset_class_id> | 0x00 | <nft_id> -> uint64
```
