package keeper

import (
	"context"
	"errors"
	"fmt"

	"cosmossdk.io/collections"

	sdk "github.com/cosmos/cosmos-sdk/types"

	metadatatypes "github.com/provenance-io/provenance/x/metadata/types"
	"github.com/provenance-io/provenance/x/registry/types"
)

// insertRegistry stores a new registry entry. If it is for a Provenance Metadata Scope, the scope must
// not already have an entry under any key, and the new entry is added to the scope index.
func (k Keeper) insertRegistry(ctx context.Context, entry types.RegistryEntry) error {
	if scopeAddr, isScope := types.MetadataScopeID(entry.Key.NftId); isScope {
		existing, err := k.getScopeEntryKey(ctx, scopeAddr)
		if err != nil {
			return err
		}
		if existing != nil {
			return fmt.Errorf("scope %s is registered under asset class id %q: %w",
				scopeAddr, existing.AssetClassId, types.NewErrCodeRegistryAlreadyExists(existing.String()))
		}
		if err = k.ScopeEntries.Set(ctx, scopeAddr, *entry.Key); err != nil {
			return fmt.Errorf("could not index registry entry for scope %s: %w", scopeAddr, err)
		}
	}
	if err := k.Registry.Set(ctx, entry.Key.CollKey(), entry); err != nil {
		return fmt.Errorf("could not set registry entry: %w", err)
	}
	return nil
}

// getScopeEntryKey returns the key of the registry entry for a scope, or nil if it doesn't have one.
func (k Keeper) getScopeEntryKey(ctx context.Context, scopeAddr metadatatypes.MetadataAddress) (*types.RegistryKey, error) {
	key, err := k.ScopeEntries.Get(ctx, scopeAddr)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("could not look up registry entry for scope %s: %w", scopeAddr, err)
	}
	return &key, nil
}

// removeScopeEntry removes the scope index entry that points to key, if there is one.
func (k Keeper) removeScopeEntry(ctx context.Context, key *types.RegistryKey) error {
	scopeAddr, isScope := types.MetadataScopeID(key.NftId)
	if !isScope {
		return nil
	}
	indexed, err := k.getScopeEntryKey(ctx, scopeAddr)
	if err != nil {
		return err
	}
	if !indexed.Equals(key) {
		return nil
	}
	if err = k.ScopeEntries.Remove(ctx, scopeAddr); err != nil {
		return fmt.Errorf("could not remove registry entry index for scope %s: %w", scopeAddr, err)
	}
	return nil
}

// GetRegistryForNFT returns the registry entry that governs the NFT in key, or nil if it has none. It
// differs from GetRegistry for a Provenance Metadata Scope, which it finds even if key has a different
// asset class id or spelling than the scope was registered with. If older state has several entries for
// the scope, it returns the indexed one, even if key is the exact key of another. Use it when the lack of
// an entry grants access, so that a key can't be written to miss the entry.
func (k Keeper) GetRegistryForNFT(ctx context.Context, key *types.RegistryKey) (*types.RegistryEntry, error) {
	if scopeAddr, isScope := types.MetadataScopeID(key.NftId); isScope {
		indexed, err := k.getScopeEntryKey(ctx, scopeAddr)
		if err != nil {
			return nil, err
		}
		if indexed != nil {
			return k.GetRegistry(ctx, indexed)
		}
	}
	return k.GetRegistry(ctx, key)
}

// rebuildScopeEntries adds every scope's registry entry to the scope index. Entries stored before
// scopes were limited to one may include several for the same scope. None are deleted: the one keyed by
// the scope's current specification is indexed, or else the first in key order, and each conflict is
// logged.
func (k Keeper) rebuildScopeEntries(ctx context.Context) error {
	var scopes []metadatatypes.MetadataAddress
	chosen := make(map[string]types.RegistryKey)
	logger := sdk.UnwrapSDKContext(ctx).Logger().With("module", types.ModuleName)

	err := k.Registry.Walk(ctx, nil, func(collKey collections.Pair[string, string], _ types.RegistryEntry) (bool, error) {
		scopeAddr, isScope := types.MetadataScopeID(collKey.K2())
		if !isScope {
			return false, nil
		}
		key := types.RegistryKey{AssetClassId: collKey.K1(), NftId: collKey.K2()}
		current, found := chosen[string(scopeAddr)]
		if !found {
			scopes = append(scopes, scopeAddr)
			chosen[string(scopeAddr)] = key
			return false, nil
		}
		if k.validateScopeAssetClass(ctx, &current) != nil && k.validateScopeAssetClass(ctx, &key) == nil {
			current, key = key, current
			chosen[string(scopeAddr)] = current
		}
		logger.Error("scope has more than one registry entry",
			"scope", scopeAddr.String(), "indexed", current.AssetClassId+"/"+current.NftId, "not_indexed", key.AssetClassId+"/"+key.NftId)
		return false, nil
	})
	if err != nil {
		return fmt.Errorf("could not read registry entries: %w", err)
	}

	for _, scopeAddr := range scopes {
		if err = k.ScopeEntries.Set(ctx, scopeAddr, chosen[string(scopeAddr)]); err != nil {
			return fmt.Errorf("could not index registry entry for scope %s: %w", scopeAddr, err)
		}
	}
	return nil
}
