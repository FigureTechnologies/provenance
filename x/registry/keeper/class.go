package keeper

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"cosmossdk.io/collections"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/query"

	"github.com/provenance-io/provenance/x/registry/types"
)

// GetRegistryClass returns the registry class for the given id. If no class exists for the id, it
// returns nil, nil.
func (k Keeper) GetRegistryClass(ctx context.Context, registryClassID string) (*types.RegistryClass, error) {
	class, err := k.RegistryClasses.Get(ctx, registryClassID)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &class, nil
}

// HasRegistryClass reports whether a registry class exists for the given id.
func (k Keeper) HasRegistryClass(ctx context.Context, registryClassID string) (bool, error) {
	return k.RegistryClasses.Has(ctx, registryClassID)
}

// validateRegistryClassForEntry verifies that an entry may reference the given registry class id.
// When the id is empty there is nothing to check. Otherwise the class must exist and its asset
// class id must match the entry's asset class id; a registry class only governs entries within its
// own asset class, so a mismatch would resolve authorization against the wrong policy tier.
func (k Keeper) validateRegistryClassForEntry(ctx context.Context, registryClassID, assetClassID string) error {
	if registryClassID == "" {
		return nil
	}
	class, err := k.GetRegistryClass(ctx, registryClassID)
	if err != nil {
		return err
	}
	if class == nil {
		return types.NewErrCodeRegistryClassNotFound(registryClassID)
	}
	if class.AssetClassId != assetClassID {
		return types.NewErrCodeRegistryClassAssetMismatch(registryClassID, class.AssetClassId, assetClassID)
	}
	return nil
}

// validateRegistryClassChange returns an error unless signer may change the registry class of the
// existing entry to newRegistryClassID (empty to remove it). Leaving the class unchanged, or setting
// one on an entry without a class, needs nothing here. Replacing or removing an entry's class
// requires the current class's maintainer, since the class's policies govern the entry until then.
func (k Keeper) validateRegistryClassChange(ctx context.Context, entry *types.RegistryEntry, newRegistryClassID, signer string) error {
	if entry.RegistryClassId == "" || entry.RegistryClassId == newRegistryClassID {
		return nil
	}
	class, err := k.GetRegistryClass(ctx, entry.RegistryClassId)
	if err != nil {
		return fmt.Errorf("could not get registry class %q: %w", entry.RegistryClassId, err)
	}
	if class == nil {
		// Fail closed rather than let a missing class be replaced by anyone.
		return types.NewErrCodeRegistryClassNotFound(entry.RegistryClassId)
	}
	if signer != class.Maintainer {
		return types.NewErrCodeUnauthorized(fmt.Sprintf(
			"signer %q is not the maintainer of registry class %q, so cannot change the entry's registry class",
			signer, entry.RegistryClassId))
	}
	return nil
}

// SetRegistryClass stores a registry class in state.
func (k Keeper) SetRegistryClass(ctx context.Context, class types.RegistryClass) error {
	return k.RegistryClasses.Set(ctx, class.RegistryClassId, class)
}

// CreateRegistryClass stores a new registry class. It returns an error if a class already exists
// with the same id.
func (k Keeper) CreateRegistryClass(ctx context.Context, class types.RegistryClass) error {
	return k.createRegistryClass(ctx, class, "", "")
}

func (k Keeper) createRegistryClass(ctx context.Context, class types.RegistryClass, reason, memo string) error {
	if err := class.Validate(); err != nil {
		return err
	}

	has, err := k.RegistryClasses.Has(ctx, class.RegistryClassId)
	if err != nil {
		return fmt.Errorf("could not check if registry class exists: %w", err)
	}
	if has {
		return types.NewErrCodeRegistryClassExists(class.RegistryClassId)
	}

	if err = k.SetRegistryClass(ctx, class); err != nil {
		return fmt.Errorf("could not set registry class: %w", err)
	}

	k.EmitEvent(ctx, types.NewEventRegistryClassCreated(&class, reason, memo))
	return nil
}

// UpdateRegistryClassRoleAuthorization replaces the authorization rules for an existing registry
// class. Only the current maintainer (the provided signer) may update the rules. The asset class id
// is immutable; the maintainer can only be changed with UpdateRegistryClassMaintainer.
func (k Keeper) UpdateRegistryClassRoleAuthorization(ctx context.Context, signer, registryClassID string, roleAuths []types.RoleAuthorization) error {
	return k.updateRegistryClassRoleAuthorization(ctx, signer, registryClassID, roleAuths, "", "", false)
}

func (k Keeper) updateRegistryClassRoleAuthorization(ctx context.Context, signer, registryClassID string, roleAuths []types.RoleAuthorization, reason, memo string, requireReason bool) error {
	class, err := k.GetRegistryClass(ctx, registryClassID)
	if err != nil {
		return fmt.Errorf("could not get registry class: %w", err)
	}
	if class == nil {
		return types.NewErrCodeRegistryClassNotFound(registryClassID)
	}

	if signer != class.Maintainer {
		return types.NewErrCodeUnauthorized(
			fmt.Sprintf("signer %q is not the maintainer of registry class %q", signer, registryClassID),
		)
	}
	if requireReason {
		if err = types.ValidateRequiredReason(reason); err != nil {
			return err
		}
	}

	class.RoleAuthorizations = roleAuths
	if err = class.Validate(); err != nil {
		return err
	}
	if err = k.SetRegistryClass(ctx, *class); err != nil {
		return fmt.Errorf("could not set registry class: %w", err)
	}

	k.EmitEvent(ctx, types.NewEventRegistryClassUpdated(class, reason, memo))
	return nil
}

// UpdateRegistryClassMaintainer transfers a registry class to newMaintainer. If signer is not empty,
// it must be the current maintainer; the caller is responsible for authorizing an empty signer (e.g.
// a governance proposal). The new maintainer must differ from the current one.
func (k Keeper) UpdateRegistryClassMaintainer(ctx context.Context, signer, registryClassID, newMaintainer string) error {
	return k.updateRegistryClassMaintainer(ctx, signer, registryClassID, newMaintainer, "", "", false)
}

func (k Keeper) updateRegistryClassMaintainer(ctx context.Context, signer, registryClassID, newMaintainer, reason, memo string, requireReason bool) error {
	class, err := k.GetRegistryClass(ctx, registryClassID)
	if err != nil {
		return fmt.Errorf("could not get registry class: %w", err)
	}
	if class == nil {
		return types.NewErrCodeRegistryClassNotFound(registryClassID)
	}

	if signer != "" && signer != class.Maintainer {
		return types.NewErrCodeUnauthorized(
			fmt.Sprintf("signer %q is not the maintainer of registry class %q", signer, registryClassID),
		)
	}
	if requireReason {
		if err = types.ValidateRequiredReason(reason); err != nil {
			return err
		}
	}
	if strings.EqualFold(newMaintainer, class.Maintainer) {
		return types.NewErrCodeInvalidField("new_maintainer",
			"%q is already the maintainer of registry class %q", newMaintainer, registryClassID)
	}

	previous := class.Maintainer
	class.Maintainer = newMaintainer
	if err = class.Validate(); err != nil {
		return err
	}
	if err = k.SetRegistryClass(ctx, *class); err != nil {
		return fmt.Errorf("could not set registry class: %w", err)
	}

	k.EmitEvent(ctx, types.NewEventRegistryClassMaintainerUpdated(registryClassID, previous, newMaintainer, reason, memo))
	return nil
}

// GetRegistryClasses returns the registry classes paginated.
func (k Keeper) GetRegistryClasses(ctx context.Context, pagination *query.PageRequest) ([]types.RegistryClass, *query.PageResponse, error) {
	classes, pageRes, err := query.CollectionPaginate(ctx, k.RegistryClasses, pagination, func(_ string, class types.RegistryClass) (types.RegistryClass, error) {
		return class, nil
	})
	if err != nil {
		return nil, nil, err
	}
	return classes, pageRes, nil
}

// roleAuthorizationsForEntry resolves the effective role authorization policies that govern role
// updates for the given registry entry, implementing the two-tier resolution:
//
//  1. Registry class level (highest priority): if the entry references a registry class that
//     exists, use the authorization rules defined by that class.
//  2. Module params default (fallback): otherwise use the module's default policies (governance-
//     managed via MsgUpdateParams). Roles not covered by the returned map fall back to legacy
//     NFT-owner authorization at the call site.
//
// It returns a deterministic error (rather than panicking) when a referenced class cannot be
// resolved: a store read error, a class that is absent from state, or a class whose asset class
// does not match the entry. These conditions indicate inconsistent state and must fail closed,
// never silently downgrading to a weaker authorization tier, but they must also not halt block
// processing.
func (k Keeper) roleAuthorizationsForEntry(ctx context.Context, entry *types.RegistryEntry) (map[types.RegistryRole]types.RoleAuthorization, error) {
	if entry != nil && entry.RegistryClassId != "" {
		class, err := k.GetRegistryClass(ctx, entry.RegistryClassId)
		if err != nil {
			// A store/read error must not silently downgrade to a weaker fallback policy.
			return nil, fmt.Errorf("could not resolve registry class %q for authorization: %w", entry.RegistryClassId, err)
		}
		if class == nil {
			// The entry references a registry class that is not present in state. Falling back to
			// params/legacy here would be an implicit fail-open authorization downgrade, so fail
			// closed instead.
			return nil, types.NewErrCodeRegistryClassNotFound(entry.RegistryClassId)
		}
		// Defense in depth: enforcement at write time (register, bulk update, genesis) keeps the
		// referenced class scoped to the entry's asset class. If a mismatched class is ever found in
		// state, fail closed rather than resolve authorization against the wrong policy tier.
		if entry.Key != nil && class.AssetClassId != entry.Key.AssetClassId {
			return nil, types.NewErrCodeRegistryClassAssetMismatch(entry.RegistryClassId, class.AssetClassId, entry.Key.AssetClassId)
		}
		return types.RoleAuthorizationMapFrom(class.RoleAuthorizations), nil
	}
	return k.GetParams(ctx).RoleAuthorizationMap(), nil
}

// registryClassMaintainer resolves the maintainer of the registry class associated with the given
// entry. It fails closed (returns an error) if the entry has no registry class, the class cannot be
// read or is absent from state, the class does not govern the entry's asset class, or the class's
// maintainer is not a valid address. It never falls back to any other role.
func (k Keeper) registryClassMaintainer(ctx context.Context, entry *types.RegistryEntry) (string, error) {
	if entry == nil || entry.RegistryClassId == "" {
		return "", types.NewErrCodeUnauthorized("registry entry is not associated with a registry class, so it has no registry class maintainer")
	}
	class, err := k.GetRegistryClass(ctx, entry.RegistryClassId)
	if err != nil {
		return "", fmt.Errorf("could not resolve registry class %q: %w", entry.RegistryClassId, err)
	}
	if class == nil {
		return "", types.NewErrCodeRegistryClassNotFound(entry.RegistryClassId)
	}
	if entry.Key != nil && class.AssetClassId != entry.Key.AssetClassId {
		return "", types.NewErrCodeRegistryClassAssetMismatch(entry.RegistryClassId, class.AssetClassId, entry.Key.AssetClassId)
	}
	if _, err = sdk.AccAddressFromBech32(class.Maintainer); err != nil {
		return "", types.NewErrCodeUnauthorized(fmt.Sprintf("registry class %q has an invalid maintainer address: %v", entry.RegistryClassId, err))
	}
	return class.Maintainer, nil
}
