package keeper

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"cosmossdk.io/collections"
	"cosmossdk.io/core/store"

	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/query"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	"github.com/cosmos/gogoproto/proto"

	"github.com/provenance-io/provenance/x/registry/types"
)

// Keeper defines the registry keeper.
type Keeper struct {
	cdc                codec.BinaryCodec
	schema             collections.Schema
	Registry           collections.Map[collections.Pair[string, string], types.RegistryEntry]
	PendingRoleChanges collections.Map[string, types.PendingRoleChange]
	RegistryClasses    collections.Map[string, types.RegistryClass]
	Params             collections.Item[types.Params]

	// PendingRoleChangeExpirations indexes pending role changes that have an expiry by their
	// expiration (unix nanoseconds) and change id, so expired changes can be pruned in BeginBlock.
	PendingRoleChangeExpirations collections.KeySet[collections.Pair[int64, string]]

	// PendingRoleChangesByEntry indexes pending role changes by their registry entry key and change
	// id, so the changes for one entry can be found without reading every pending change.
	PendingRoleChangesByEntry collections.KeySet[collections.Pair[collections.Pair[string, string], string]]

	// ScopeEntries indexes registry entries for Provenance Metadata Scopes by scope id. A scope has at
	// most one entry, even if the scope's specification changes after it was registered.
	ScopeEntries collections.Map[[]byte, types.RegistryKey]

	// Registrations counts the times that a registry key was unregistered with pending role changes left
	// behind. It is part of a pending change's base hash, so those changes cannot apply to a later entry.
	Registrations collections.Map[collections.Pair[string, string], uint64]

	authority string

	NFTKeeper      NFTKeeper
	MetadataKeeper MetadataKeeper
}

// NewKeeper returns a new registry Keeper
func NewKeeper(cdc codec.BinaryCodec, storeService store.KVStoreService, nftKeeper NFTKeeper, metaDataKeeper MetadataKeeper) Keeper {
	sb := collections.NewSchemaBuilder(storeService)

	rk := Keeper{
		cdc: cdc,

		Registry: collections.NewMap(
			sb,
			collections.NewPrefix(registryPrefix),
			"registry",
			collections.PairKeyCodec(collections.StringKey, collections.StringKey),
			codec.CollValue[types.RegistryEntry](cdc),
		),

		PendingRoleChanges: collections.NewMap(
			sb,
			collections.NewPrefix(pendingRoleChangePrefix),
			"pending_role_changes",
			collections.StringKey,
			codec.CollValue[types.PendingRoleChange](cdc),
		),

		PendingRoleChangeExpirations: collections.NewKeySet(
			sb,
			collections.NewPrefix(pendingRoleChangeExpirationPrefix),
			"pending_role_change_expirations",
			collections.PairKeyCodec(collections.Int64Key, collections.StringKey),
		),

		PendingRoleChangesByEntry: collections.NewKeySet(
			sb,
			collections.NewPrefix(pendingRoleChangeByEntryPrefix),
			"pending_role_changes_by_entry",
			collections.PairKeyCodec(
				collections.PairKeyCodec(collections.StringKey, collections.StringKey),
				collections.StringKey,
			),
		),

		ScopeEntries: collections.NewMap(
			sb,
			collections.NewPrefix(scopeEntryPrefix),
			"scope_entries",
			collections.BytesKey,
			codec.CollValue[types.RegistryKey](cdc),
		),

		Registrations: collections.NewMap(
			sb,
			collections.NewPrefix(registrationPrefix),
			"registrations",
			collections.PairKeyCodec(collections.StringKey, collections.StringKey),
			collections.Uint64Value,
		),

		RegistryClasses: collections.NewMap(
			sb,
			collections.NewPrefix(registryClassPrefix),
			"registry_classes",
			collections.StringKey,
			codec.CollValue[types.RegistryClass](cdc),
		),

		Params: collections.NewItem(
			sb,
			collections.NewPrefix(paramsPrefix),
			"params",
			codec.CollValue[types.Params](cdc),
		),

		authority: authtypes.NewModuleAddress(govtypes.ModuleName).String(),

		NFTKeeper:      nftKeeper,
		MetadataKeeper: metaDataKeeper,
	}

	// Build and set the schema
	schema, err := sb.Build()
	if err != nil {
		panic(err)
	}
	rk.schema = schema

	return rk
}

// EmitEvent emits an event.
func (k Keeper) EmitEvent(ctx context.Context, tev proto.Message) {
	err := sdk.UnwrapSDKContext(ctx).EventManager().EmitTypedEvent(tev)
	if err != nil {
		// The only reason we'd get an error here is if the event isn't defined correctly in the protos.
		// But we already know all of them are, so we should never see this.
		panic(fmt.Errorf("could not emit typed event %#v: %w", tev, err))
	}
}

// EmitEvents emits multiple events at once.
func (k Keeper) EmitEvents(ctx context.Context, tevs ...proto.Message) {
	err := sdk.UnwrapSDKContext(ctx).EventManager().EmitTypedEvents(tevs...)
	if err != nil {
		// The only reason we'd get an error here is if the event isn't defined correctly in the protos.
		// But we already know all of them are, so we should never see this.
		panic(fmt.Errorf("could not emit typed events %#v: %w", tevs, err))
	}
}

// CreateDefaultRegistry generates a default registry for a given nft key.
func (k Keeper) CreateDefaultRegistry(ctx context.Context, ownerAddrStr string, key *types.RegistryKey) error {
	// Set the default roles for originator and servicer.
	roles := make([]types.RolesEntry, 1)
	roles[0] = types.RolesEntry{
		Role:      types.RegistryRole_REGISTRY_ROLE_ORIGINATOR,
		Addresses: []string{ownerAddrStr},
	}

	return k.CreateRegistry(ctx, key, roles, "")
}

// CreateRegistry stores a new registry entry in state.
// Returns an error if the registry already exists, or if there's a problem.
func (k Keeper) CreateRegistry(ctx context.Context, key *types.RegistryKey, roles []types.RolesEntry, registryClassID string) error {
	return k.createRegistry(ctx, key, roles, registryClassID, "", "")
}

func (k Keeper) createRegistry(ctx context.Context, key *types.RegistryKey, roles []types.RolesEntry, registryClassID, reason, memo string) error {
	if key == nil {
		return fmt.Errorf("registry key must not be nil")
	}

	// Defense in depth: enforce the registry class invariant at the keeper layer so invalid state
	// cannot be introduced via direct keeper calls (other modules/tests) that bypass the msg and
	// genesis validation paths. When set, the class must exist and be scoped to this entry's asset
	// class; otherwise authorization would later resolve against the wrong policy tier.
	if err := k.validateRegistryClassForEntry(ctx, registryClassID, key.AssetClassId); err != nil {
		return err
	}
	if err := k.validateScopeAssetClass(ctx, key); err != nil {
		return err
	}

	// Already exists check
	has, err := k.Registry.Has(ctx, key.CollKey())
	if err != nil {
		return fmt.Errorf("could not check if registry already exists: %w", err)
	}
	if has {
		return types.NewErrCodeRegistryAlreadyExists(key.String())
	}

	entry := types.RegistryEntry{
		Key:             key,
		Roles:           roles,
		RegistryClassId: registryClassID,
	}
	if err = k.validateRolesPermittedByClass(ctx, &entry); err != nil {
		return err
	}
	if err = k.validateSingleAddressRoles(ctx, &entry); err != nil {
		return err
	}

	if err = k.insertRegistry(ctx, entry); err != nil {
		return err
	}

	k.EmitEvent(ctx, types.NewEventNFTRegistered(key, reason, memo))
	for _, entry := range roles {
		k.EmitEvent(ctx, types.NewEventRoleGranted(key, entry.Role, entry.Addresses))
	}
	return nil
}

func (k Keeper) DeleteRegistry(ctx context.Context, key *types.RegistryKey) error {
	return k.deleteRegistry(ctx, key, "", "", "")
}

func (k Keeper) deleteRegistry(ctx context.Context, key *types.RegistryKey, signer, reason, memo string) error {
	reg, err := k.GetRegistry(ctx, key)
	if err != nil {
		return fmt.Errorf("could not get registry: %w", err)
	}
	if reg == nil {
		return types.NewErrCodeRegistryNotFound(key.String())
	}

	err = k.Registry.Remove(ctx, key.CollKey())
	if err != nil {
		return fmt.Errorf("error removing registry: %w", err)
	}
	if err = k.removeScopeEntry(ctx, key); err != nil {
		return err
	}

	if err = k.removePendingRoleChangesForEntry(ctx, key); err != nil {
		return err
	}

	k.EmitEvent(ctx, types.NewEventNFTUnregistered(key, signer, reason, memo))
	for _, entry := range reg.Roles {
		k.EmitEvent(ctx, types.NewEventRoleRevoked(key, entry.Role, entry.Addresses))
	}
	return nil
}

func (k Keeper) GrantRole(ctx context.Context, key *types.RegistryKey, role types.RegistryRole, addrs []string) error {
	if role == types.RegistryRole_REGISTRY_ROLE_UNSPECIFIED {
		return types.NewErrCodeInvalidRole(role.String())
	}

	registryEntry, err := k.Registry.Get(ctx, key.CollKey())
	if err != nil {
		return types.NewErrCodeRegistryNotFound(key.String())
	}

	// Identify which entry has the role we want.
	roleI := -1
	for i, roleEntry := range registryEntry.Roles {
		if roleEntry.Role == role {
			roleI = i
			break
		}
	}
	// If the role doesn't exist yet in the list, add it now.
	if roleI == -1 {
		roleI = len(registryEntry.Roles)
		registryEntry.Roles = append(registryEntry.Roles, types.RolesEntry{Role: role})
	}

	// Determine if any of the new grants are already authorized, and if so error out.
	authorized := registryEntry.Roles[roleI].Addresses
	authorizedMap := make(map[string]struct{})
	for _, a := range authorized {
		authorizedMap[a] = struct{}{}
	}
	for _, a := range addrs {
		if _, found := authorizedMap[a]; found {
			return types.NewErrCodeAddressAlreadyHasRole(a, role.String())
		}
	}

	// Add the addresses to the role.
	registryEntry.Roles[roleI].Addresses = append(registryEntry.Roles[roleI].Addresses, addrs...)
	if err = k.validateSingleAddressRoles(ctx, &registryEntry); err != nil {
		return err
	}

	// Store the updated entry.
	if err = k.Registry.Set(ctx, key.CollKey(), registryEntry); err != nil {
		return fmt.Errorf("failed to set registry entry: %w", err)
	}

	k.EmitEvent(ctx, types.NewEventRoleGranted(key, role, addrs))
	return nil
}

func (k Keeper) RevokeRole(ctx context.Context, key *types.RegistryKey, role types.RegistryRole, addrs []string) error {
	registryEntry, err := k.Registry.Get(ctx, key.CollKey())
	if err != nil {
		return types.NewErrCodeRegistryNotFound(key.String())
	}

	// Identify which entry has the role we want.
	roleI := -1
	for i, roleEntry := range registryEntry.Roles {
		if roleEntry.Role == role {
			roleI = i
			break
		}
	}
	if roleI == -1 {
		return types.NewErrCodeInvalidRole(role.String())
	}

	// Make sure all addrs to remove are already granted the role.
	authorizedMap := make(map[string]struct{})
	authorized := registryEntry.Roles[roleI].Addresses
	for _, a := range authorized {
		authorizedMap[a] = struct{}{}
	}
	addrsMap := make(map[string]struct{})
	for _, a := range addrs {
		if _, found := authorizedMap[a]; !found {
			return types.NewErrCodeAddressDoesNotHaveRole(a, role.String())
		}
		addrsMap[a] = struct{}{}
	}

	// Create a new list of addresss that doesn't have the addrs in it.
	registryEntry.Roles[roleI].Addresses = nil
	for _, addr := range authorized {
		if _, found := addrsMap[addr]; !found {
			registryEntry.Roles[roleI].Addresses = append(registryEntry.Roles[roleI].Addresses, addr)
		}
	}

	// If the list is now empty, remove that role entry.
	if len(registryEntry.Roles[roleI].Addresses) == 0 {
		switch roleI {
		case 0:
			registryEntry.Roles = registryEntry.Roles[1:]
		case len(registryEntry.Roles) - 1:
			registryEntry.Roles = registryEntry.Roles[:roleI]
		default:
			registryEntry.Roles = append(registryEntry.Roles[:roleI], registryEntry.Roles[roleI+1:]...)
		}
	}

	// Save the updated registry entry
	if err = k.Registry.Set(ctx, key.CollKey(), registryEntry); err != nil {
		return err
	}

	k.EmitEvent(ctx, types.NewEventRoleRevoked(key, role, addrs))
	return nil
}

// roleChangeSigners resolves the RoleSigner entries describing who authorized a role change for the
// given role. For a policy-governed role it returns the satisfying authorization path's signers; for
// a non-policy role it returns the NFT owner among the approvers (the legacy fallback). before is the
// pre-mutation entry, newAddrs the addresses being assigned to the role, and approvers the signers.
func (k Keeper) roleChangeSigners(ctx context.Context, before *types.RegistryEntry, role types.RegistryRole, newAddrs, approvers []string) ([]types.RoleSigner, error) {
	roleAuths, err := k.roleAuthorizationsForEntry(ctx, before)
	if err != nil {
		return nil, err
	}
	if roleAuth, ok := roleAuths[role]; ok {
		return k.CollectSatisfyingSigners(ctx, roleAuth, before, newAddrs, approvers), nil
	}
	// Class-governed entries deny omitted roles and never fall back to NFT-owner authorization.
	if before.RegistryClassId != "" {
		return nil, nil
	}
	for _, a := range approvers {
		if k.ValidateNFTOwner(ctx, &before.Key.AssetClassId, &before.Key.NftId, a) == nil {
			return []types.RoleSigner{types.NewNFTOwnerSigner(a)}, nil
		}
	}
	return nil, nil
}

// signersUseMaintainer reports whether any satisfying signer acted under REGISTRY_CLASS_ROLE_MAINTAINER.
func signersUseMaintainer(signers []types.RoleSigner) bool {
	maintainerRole := types.RegistryClassRole_REGISTRY_CLASS_ROLE_MAINTAINER.String()
	for _, s := range signers {
		if s.Role == maintainerRole {
			return true
		}
	}
	return false
}

// emitRoleUpdated emits the comprehensive EventRoleUpdated for a single role, reading the
// post-mutation addresses from state. before is the pre-mutation entry (source of previous
// addresses and registry class id), signers is the authorizing signer set, and proposer is the
// address that initiated the change. It returns a deterministic error (rather than panicking) if
// the post-mutation read-back fails, so an inconsistent store cannot halt block processing.
func (k Keeper) emitRoleUpdated(ctx context.Context, before *types.RegistryEntry, role types.RegistryRole, signers []types.RoleSigner, proposer, reason, memo string) error {
	previous := before.GetRoleAddrs(role)
	var current []string
	after, err := k.GetRegistry(ctx, before.Key)
	if err != nil {
		// The mutation has already been committed; a read-back error means the store is
		// inconsistent. Surface the error rather than emit a misleading audit event with empty
		// addresses; returning it rolls back the transaction deterministically.
		return fmt.Errorf("could not read back registry %q for EventRoleUpdated: %w", before.Key.String(), err)
	}
	// after may legitimately be nil if the role change removed the entry's last role and the entry
	// was cleaned up; in that case current is correctly empty.
	if after != nil {
		current = after.GetRoleAddrs(role)
	}
	k.EmitEvent(ctx, types.NewEventRoleUpdated(before.Key, before.RegistryClassId, role, previous, current, signers, proposer, reason, memo))
	return nil
}

func (k Keeper) HasRole(ctx context.Context, key *types.RegistryKey, role types.RegistryRole, address string) (bool, error) {
	registryEntry, err := k.Registry.Get(ctx, key.CollKey())
	if err != nil {
		return false, err
	}

	// Search to see if the address has the role
	for _, roleEntry := range registryEntry.Roles {
		if roleEntry.Role == role {
			if slices.Contains(roleEntry.Addresses, address) {
				return true, nil
			}
			// If we found the role (but not the addr), break out of the loop; nothing left to check.
			break
		}
	}

	return false, nil
}

func (k Keeper) ValidateRegistryExists(ctx context.Context, key *types.RegistryKey) error {
	has, err := k.Registry.Has(ctx, key.CollKey())
	if err != nil {
		return fmt.Errorf("error checking if registry exists: %w", err)
	}
	if !has {
		return types.NewErrCodeRegistryNotFound(key.String())
	}
	return nil
}

// GetRegistry returns a registry entry for a given key. If the registry entry is not found, it returns nil, nil.
func (k Keeper) GetRegistry(ctx context.Context, key *types.RegistryKey) (*types.RegistryEntry, error) {
	registryEntry, err := k.Registry.Get(ctx, key.CollKey())
	if err != nil {
		// Eat the not found error as it is expected, and return nil.
		if errors.Is(err, collections.ErrNotFound) {
			return nil, nil
		}

		return nil, err
	}

	return &registryEntry, nil
}

// SetRegistry sets a registry entry for a given key.
func (k Keeper) SetRegistry(ctx context.Context, entry types.RegistryEntry) error {
	return k.Registry.Set(ctx, entry.Key.CollKey(), entry)
}

// SetRoles atomically sets the desired state for one or more roles on a registry entry.
// Each RoleUpdate specifies a role and the complete desired set of addresses; an empty
// address list clears the role entirely.
func (k Keeper) SetRoles(ctx context.Context, key *types.RegistryKey, roleUpdates []types.RoleUpdate) error {
	orig, err := k.Registry.Get(ctx, key.CollKey())
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return types.NewErrCodeRegistryNotFound(key.String())
		}
		return fmt.Errorf("failed to get registry entry: %w", err)
	}

	entry := withRoleUpdates(orig, roleUpdates)
	if err = k.validateSingleAddressRoles(ctx, &entry); err != nil {
		return err
	}

	if err = k.Registry.Set(ctx, key.CollKey(), entry); err != nil {
		return fmt.Errorf("failed to set registry entry: %w", err)
	}

	grantEvents, revokeEvents := types.GetChangeEvents(&orig, &entry)
	for _, tev := range grantEvents {
		k.EmitEvent(ctx, tev)
	}
	for _, tev := range revokeEvents {
		k.EmitEvent(ctx, tev)
	}
	return nil
}

// withRoleUpdates returns a copy of entry with the desired-state role updates applied. Each update
// sets the complete address list for its role, and an empty address list clears the role. The
// returned entry shares no Roles or Addresses slices with entry.
func withRoleUpdates(entry types.RegistryEntry, roleUpdates []types.RoleUpdate) types.RegistryEntry {
	roles := make([]types.RolesEntry, 0, len(entry.Roles))
	for _, re := range entry.Roles {
		roles = append(roles, types.RolesEntry{Role: re.Role, Addresses: slices.Clone(re.Addresses)})
	}

	for _, update := range roleUpdates {
		roleI := slices.IndexFunc(roles, func(re types.RolesEntry) bool { return re.Role == update.Role })
		switch {
		case len(update.Addresses) == 0:
			if roleI >= 0 {
				roles = slices.Delete(roles, roleI, roleI+1)
			}
		case roleI >= 0:
			roles[roleI].Addresses = slices.Clone(update.Addresses)
		default:
			roles = append(roles, types.RolesEntry{Role: update.Role, Addresses: slices.Clone(update.Addresses)})
		}
	}

	entry.Roles = roles
	return entry
}

// roleNotAuthorizedByClassError returns the error used when a class-governed entry attempts to
// seed or modify a role that has no authorization policy in its registry class.
func roleNotAuthorizedByClassError(role types.RegistryRole, registryClassID string) error {
	return types.NewErrCodeUnauthorized(
		fmt.Sprintf("role %s is not authorized by registry class %q", role.ShortString(), registryClassID),
	)
}

// authorizeRoleChange checks whether signers are authorized to update role on entry given the
// resolved policy map roleAuths. When role has a policy in roleAuths, that policy governs. When
// role is omitted:
//   - If the entry has a registry class, the change is denied (fail closed; no NFT-owner fallback).
//   - Otherwise, legacy NFT-owner authorization applies: at least one signer must own the NFT.
func (k Keeper) authorizeRoleChange(ctx context.Context, roleAuths map[types.RegistryRole]types.RoleAuthorization, entry *types.RegistryEntry, role types.RegistryRole, newAddrs, signers []string) error {
	if roleAuth, ok := roleAuths[role]; ok {
		return k.ValidateRoleChangeAuthorization(ctx, roleAuth, entry, newAddrs, signers)
	}
	if entry.RegistryClassId != "" {
		return roleNotAuthorizedByClassError(role, entry.RegistryClassId)
	}
	for _, s := range signers {
		if k.ValidateNFTOwner(ctx, &entry.Key.AssetClassId, &entry.Key.NftId, s) == nil {
			return nil
		}
	}
	if len(signers) == 1 {
		return k.ValidateNFTOwner(ctx, &entry.Key.AssetClassId, &entry.Key.NftId, signers[0])
	}
	return types.NewErrCodeUnauthorized(
		"role " + role.ShortString() + " has no authorization policy; the NFT owner must approve",
	)
}

// validateRolesPermittedByClass returns an error if entry is associated with a registry class and
// contains any role that has no authorization policy in that class.
func (k Keeper) validateRolesPermittedByClass(ctx context.Context, entry *types.RegistryEntry) error {
	if entry == nil || entry.RegistryClassId == "" {
		return nil
	}
	roleAuths, err := k.roleAuthorizationsForEntry(ctx, entry)
	if err != nil {
		return err
	}
	for _, re := range entry.Roles {
		if _, ok := roleAuths[re.Role]; !ok {
			return roleNotAuthorizedByClassError(re.Role, entry.RegistryClassId)
		}
	}
	return nil
}

// validateSingleAddressRoles returns an error if the entry has more than one address in a role that
// its authorization policies read with ASSIGNMENT_CURRENT. That assignment requires exactly one
// address, so such an entry could never again satisfy the policies that read the role.
func (k Keeper) validateSingleAddressRoles(ctx context.Context, entry *types.RegistryEntry) error {
	roleAuths, err := k.roleAuthorizationsForEntry(ctx, entry)
	if err != nil {
		return err
	}
	return entry.ValidateSingleAddressRoles(types.SingleAddressRoles(roleAuths))
}

// GetRegistries returns the registries paginated
func (k Keeper) GetRegistries(ctx context.Context, pagination *query.PageRequest, assetClassID string) ([]types.RegistryEntry, *query.PageResponse, error) {
	var opts []func(opt *query.CollectionsPaginateOptions[collections.Pair[string, string]])
	if len(assetClassID) > 0 {
		opts = append(opts, query.WithCollectionPaginationPairPrefix[string, string](assetClassID))
	}
	ptrs, pageRes, err := query.CollectionPaginate(ctx, k.Registry, pagination, func(_ collections.Pair[string, string], entry types.RegistryEntry) (*types.RegistryEntry, error) {
		return &entry, nil
	}, opts...)
	if err != nil {
		return nil, nil, err
	}

	entries := make([]types.RegistryEntry, len(ptrs))
	for i, p := range ptrs {
		entries[i] = *p
	}
	return entries, pageRes, nil
}
