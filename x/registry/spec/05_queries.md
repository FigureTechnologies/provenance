# Registry Queries

There are several queries for inspecting registry entries, classes, pending role changes, module params, and dry-run role authorizations.

---
<!-- TOC 2 2 -->
  - [GetRegistry](#getregistry)
  - [GetRegistries](#getregistries)
  - [HasRole](#hasrole)
  - [PendingRoleChange](#pendingrolechange)
  - [PendingRoleChanges](#pendingrolechanges)
  - [RegistryClass](#registryclass)
  - [RegistryClasses](#registryclasses)
  - [Params](#params)
  - [ValidateRoleChange](#validaterolechange)


## GetRegistry

Returns the `RegistryEntry` (roles and optional `registry_class_id`) for a single `(asset_class_id, nft_id)` key.

## GetRegistries

Returns all `RegistryEntry` records paginated, optionally filtered by `asset_class_id`.

## HasRole

Checks whether a specific Bech32 `address` holds a given `RegistryRole` on a `(asset_class_id, nft_id)` key.

## PendingRoleChange

Returns a single open `PendingRoleChange` by its deterministic SHA-256 `id`.

## PendingRoleChanges

Returns open `PendingRoleChange` records paginated, optionally filtered to a single `RegistryKey` (using the `PendingRoleChangesByEntry` secondary index).

## RegistryClass

Returns a single `RegistryClass` (its `asset_class_id`, `maintainer`, and `role_authorizations`) by `registry_class_id`.

## RegistryClasses

Returns all `RegistryClass` records paginated.

## Params

Returns the registry module's governance-managed `Params` (default role authorizations for classless entries and `pending_change_expiry`).

## ValidateRoleChange

Performs a read-only dry-run authorization evaluation of a desired-state `role_updates` batch against the supplied `approvers` without writing state.
Returns `authorized: true` if every affected role's policy (and single-address invariant) is satisfied, or `authorized: false` with a detailed `error` listing every failed authorization path and signature requirement.
