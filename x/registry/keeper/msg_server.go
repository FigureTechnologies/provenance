package keeper

import (
	"context"
	"fmt"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/gogoproto/proto"

	"github.com/provenance-io/provenance/internal/antewrapper"
	"github.com/provenance-io/provenance/x/registry/types"
)

type msgServer struct {
	Keeper
}

// NewMsgServer returns an implementation of the MsgServer interface
// for the provided Keeper.
func NewMsgServer(keeper Keeper) types.MsgServer {
	return &msgServer{Keeper: keeper}
}

// RegisterNFT registers a new NFT in the registry.
// This creates a new registry entry with the specified roles and addresses.
func (k msgServer) RegisterNFT(ctx context.Context, msg *types.MsgRegisterNFT) (*types.MsgRegisterNFTResponse, error) {
	// Validate that the NFT exists
	if err := k.ValidateNFTExists(ctx, &msg.Key.AssetClassId, &msg.Key.NftId); err != nil {
		return nil, err
	}

	// Validate that the signer owns the NFT, or is the scope's value owner or a required data owner.
	if err := k.validateNFTOwnerOrScopeDataOwner(ctx, &msg.Key.AssetClassId, &msg.Key.NftId, msg.Signer); err != nil {
		return nil, err
	}

	// If a registry class is referenced, it must exist and match this entry's asset class.
	if err := k.validateRegistryClassForEntry(ctx, msg.RegistryClassId, msg.Key.AssetClassId); err != nil {
		return nil, err
	}

	// Store the registry in state.
	err := k.createRegistry(ctx, msg.Key, msg.Roles, msg.RegistryClassId, msg.Reason, msg.Memo)
	if err != nil {
		return nil, err
	}

	return &types.MsgRegisterNFTResponse{}, nil
}

// GrantRole grants a role to one or more addresses.
// This adds the specified addresses to the role for the given registry key.
func (k msgServer) GrantRole(ctx context.Context, msg *types.MsgGrantRole) (*types.MsgGrantRoleResponse, error) {
	// Ensure the registry exists and fetch the current entry for auth checks.
	entry, err := k.GetRegistry(ctx, msg.Key)
	if err != nil {
		return nil, err
	}
	if entry == nil {
		return nil, types.NewErrCodeRegistryNotFound(msg.Key.String())
	}

	roleAuths, err := k.roleAuthorizationsForEntry(ctx, entry)
	if err != nil {
		return nil, err
	}
	if err := k.authorizeRoleChange(ctx, roleAuths, entry, msg.Role, msg.Addresses, []string{msg.Signer}); err != nil {
		return nil, err
	}
	signers, err := k.roleChangeSigners(ctx, entry, msg.Role, msg.Addresses, []string{msg.Signer})
	if err != nil {
		return nil, err
	}
	if signersUseMaintainer(signers) {
		if err := types.ValidateRequiredReason(msg.Reason); err != nil {
			return nil, err
		}
	}

	// Grant the role to the addresses.
	err = k.Keeper.GrantRole(ctx, msg.Key, msg.Role, msg.Addresses)
	if err != nil {
		return nil, err
	}

	if err := k.emitRoleUpdated(ctx, entry, msg.Role, signers, msg.Signer, msg.Reason, msg.Memo); err != nil {
		return nil, err
	}

	return &types.MsgGrantRoleResponse{}, nil
}

// RevokeRole revokes a role from one or more addresses.
// This removes the specified addresses from the role for the given registry key.
func (k msgServer) RevokeRole(ctx context.Context, msg *types.MsgRevokeRole) (*types.MsgRevokeRoleResponse, error) {
	// Ensure the registry exists and fetch the current entry for auth checks.
	entry, err := k.GetRegistry(ctx, msg.Key)
	if err != nil {
		return nil, err
	}
	if entry == nil {
		return nil, types.NewErrCodeRegistryNotFound(msg.Key.String())
	}

	roleAuths, err := k.roleAuthorizationsForEntry(ctx, entry)
	if err != nil {
		return nil, err
	}
	if err := k.authorizeRoleChange(ctx, roleAuths, entry, msg.Role, nil, []string{msg.Signer}); err != nil {
		return nil, err
	}
	signers, err := k.roleChangeSigners(ctx, entry, msg.Role, nil, []string{msg.Signer})
	if err != nil {
		return nil, err
	}
	if signersUseMaintainer(signers) {
		if err := types.ValidateRequiredReason(msg.Reason); err != nil {
			return nil, err
		}
	}

	// Revoke the role from the addresses.
	err = k.Keeper.RevokeRole(ctx, msg.Key, msg.Role, msg.Addresses)
	if err != nil {
		return nil, err
	}

	if err := k.emitRoleUpdated(ctx, entry, msg.Role, signers, msg.Signer, msg.Reason, msg.Memo); err != nil {
		return nil, err
	}

	return &types.MsgRevokeRoleResponse{}, nil
}

// SetRoles atomically sets the desired state for one or more roles on a registry entry.
// Each role update specifies a role and the complete desired set of addresses for that role.
// An empty address list clears the role.
func (k msgServer) SetRoles(ctx context.Context, msg *types.MsgSetRoles) (*types.MsgSetRolesResponse, error) {
	// Ensure the registry exists and fetch the current entry for auth checks.
	entry, err := k.GetRegistry(ctx, msg.Key)
	if err != nil {
		return nil, err
	}
	if entry == nil {
		return nil, types.NewErrCodeRegistryNotFound(msg.Key.String())
	}

	roleAuths, err := k.roleAuthorizationsForEntry(ctx, entry)
	if err != nil {
		return nil, err
	}
	roleSigners := make([][]types.RoleSigner, len(msg.RoleUpdates))
	for i, update := range msg.RoleUpdates {
		// ASSIGNMENT_NEW resolves only the newly-added addresses, so authorize against the
		// additions relative to the current state (not the full desired set). A single signer
		// must satisfy the policy on its own; multi-party changes go through ProposeRoleChange.
		newAddrs := additions(entry.GetRoleAddrs(update.Role), update.Addresses)
		if err := k.authorizeRoleChange(ctx, roleAuths, entry, update.Role, newAddrs, []string{msg.Signer}); err != nil {
			return nil, err
		}
		signers, err := k.roleChangeSigners(ctx, entry, update.Role, newAddrs, []string{msg.Signer})
		if err != nil {
			return nil, err
		}
		if signersUseMaintainer(signers) {
			if err := types.ValidateRequiredReason(msg.Reason); err != nil {
				return nil, err
			}
		}
		roleSigners[i] = signers
	}

	if err := k.Keeper.SetRoles(ctx, msg.Key, msg.RoleUpdates); err != nil {
		return nil, err
	}

	for i, update := range msg.RoleUpdates {
		if err := k.emitRoleUpdated(ctx, entry, update.Role, roleSigners[i], msg.Signer, msg.Reason, msg.Memo); err != nil {
			return nil, err
		}
	}

	return &types.MsgSetRolesResponse{}, nil
}

// ProposeRoleChange opens a pending role change that accumulates single-signer approvals and
// auto-applies once the role's authorization policy is satisfied.
func (k msgServer) ProposeRoleChange(ctx context.Context, msg *types.MsgProposeRoleChange) (*types.MsgProposeRoleChangeResponse, error) {
	id, applied, err := k.ProposeRoleChangeWithMetadata(ctx, msg.Signer, msg.Key, msg.RoleUpdates, msg.Reason, msg.Memo)
	if err != nil {
		return nil, err
	}
	return &types.MsgProposeRoleChangeResponse{ChangeId: id, Applied: applied}, nil
}

// ApproveRoleChange records a single-signer approval for a pending role change and auto-applies
// it once the role's authorization policy is satisfied.
func (k msgServer) ApproveRoleChange(ctx context.Context, msg *types.MsgApproveRoleChange) (*types.MsgApproveRoleChangeResponse, error) {
	applied, expired, err := k.ApproveRoleChangeWithMetadata(ctx, msg.Signer, msg.ChangeId, msg.Reason, msg.Memo)
	if err != nil {
		return nil, err
	}
	return &types.MsgApproveRoleChangeResponse{Applied: applied, Expired: expired}, nil
}

// CancelRoleChange cancels an open pending role change. The original proposer may cancel, as may
// the maintainer of the registry class associated with the change's registry entry.
func (k msgServer) CancelRoleChange(ctx context.Context, msg *types.MsgCancelRoleChange) (*types.MsgCancelRoleChangeResponse, error) {
	change, err := k.GetPendingRoleChange(ctx, msg.ChangeId)
	if err != nil {
		return nil, err
	}
	if change == nil {
		return nil, types.NewErrCodePendingChangeNotFound(msg.ChangeId)
	}
	if change.Proposer != msg.Signer {
		if err := k.validatePendingChangeMaintainer(ctx, change, msg.Signer); err != nil {
			return nil, err
		}
		if err := types.ValidateRequiredReason(msg.Reason); err != nil {
			return nil, err
		}
	}
	if err := k.RemovePendingRoleChange(ctx, msg.ChangeId); err != nil {
		return nil, err
	}
	k.EmitEvent(ctx, types.NewEventRoleChangeCancelled(msg.ChangeId, msg.Signer, msg.Reason, msg.Memo))
	return &types.MsgCancelRoleChangeResponse{}, nil
}

// validatePendingChangeMaintainer returns nil if signer is the maintainer of the registry class
// associated with the pending change's registry entry, or an unauthorized error otherwise.
func (k msgServer) validatePendingChangeMaintainer(ctx context.Context, change *types.PendingRoleChange, signer string) error {
	notAuthorized := types.NewErrCodeUnauthorized("only the original proposer or the registry class maintainer may cancel a pending role change")
	entry, err := k.GetRegistry(ctx, change.Key)
	if err != nil {
		return err
	}
	if entry == nil || entry.RegistryClassId == "" {
		return notAuthorized
	}
	maintainer, err := k.registryClassMaintainer(ctx, entry)
	if err != nil {
		return err
	}
	if signer != maintainer {
		return notAuthorized
	}
	return nil
}

// AssociateRegistryClass associates or updates the registry class on an existing entry.
// The entry must already exist; use RegisterNFT with a registry_class_id to set it on creation.
// Auth: if the entry already has a different registry class, only that class's maintainer may
// replace it. Otherwise, the signer must be the scope's value owner or a required data owner (if the
// NFT is a Metadata Scope), or the NFT owner.
func (k msgServer) AssociateRegistryClass(ctx context.Context, msg *types.MsgAssociateRegistryClass) (*types.MsgAssociateRegistryClassResponse, error) {
	entry, err := k.GetRegistry(ctx, msg.Key)
	if err != nil {
		return nil, fmt.Errorf("could not get registry entry: %w", err)
	}
	if entry == nil {
		return nil, types.NewErrCodeRegistryNotFound(msg.Key.String())
	}

	if entry.RegistryClassId != "" && entry.RegistryClassId != msg.RegistryClassId {
		if err = k.validateRegistryClassChange(ctx, entry, msg.RegistryClassId, msg.Signer); err != nil {
			return nil, err
		}
		if err = types.ValidateRequiredReason(msg.Reason); err != nil {
			return nil, err
		}
	} else if err = k.validateNFTOwnerOrScopeDataOwner(ctx, &msg.Key.AssetClassId, &msg.Key.NftId, msg.Signer); err != nil {
		return nil, err
	}

	if err := k.validateRegistryClassForEntry(ctx, msg.RegistryClassId, entry.Key.AssetClassId); err != nil {
		return nil, err
	}
	if err := k.validateScopeAssetClass(ctx, entry.Key); err != nil {
		return nil, err
	}

	previousRegistryClassID := entry.RegistryClassId
	entry.RegistryClassId = msg.RegistryClassId
	if err := k.validateSingleAddressRoles(ctx, entry); err != nil {
		return nil, err
	}
	if err := k.SetRegistry(ctx, *entry); err != nil {
		return nil, err
	}

	k.EmitEvent(ctx, types.NewEventRegistryClassAssociated(entry.Key, entry.RegistryClassId, previousRegistryClassID, msg.Reason, msg.Memo))
	return &types.MsgAssociateRegistryClassResponse{}, nil
}

// CreateRegistryClass creates a new registry class defining asset class-level authorization rules.
func (k msgServer) CreateRegistryClass(ctx context.Context, msg *types.MsgCreateRegistryClass) (*types.MsgCreateRegistryClassResponse, error) {
	class := types.RegistryClass{
		RegistryClassId:    msg.RegistryClassId,
		AssetClassId:       msg.AssetClassId,
		Maintainer:         msg.Maintainer,
		RoleAuthorizations: msg.RoleAuthorizations,
	}
	if err := k.createRegistryClass(ctx, class, msg.Reason, msg.Memo); err != nil {
		return nil, err
	}
	return &types.MsgCreateRegistryClassResponse{}, nil
}

// UpdateRegistryClassRoleAuthorization replaces the authorization rules for an existing registry
// class. Only the current maintainer may update the rules.
func (k msgServer) UpdateRegistryClassRoleAuthorization(ctx context.Context, msg *types.MsgUpdateRegistryClassRoleAuthorization) (*types.MsgUpdateRegistryClassRoleAuthorizationResponse, error) {
	if err := k.updateRegistryClassRoleAuthorization(ctx, msg.Signer, msg.RegistryClassId, msg.RoleAuthorizations, msg.Reason, msg.Memo, true); err != nil {
		return nil, err
	}
	return &types.MsgUpdateRegistryClassRoleAuthorizationResponse{}, nil
}

// UpdateRegistryClassMaintainer transfers a registry class to a new maintainer. The signer must be the
// current maintainer.
func (k msgServer) UpdateRegistryClassMaintainer(ctx context.Context, msg *types.MsgUpdateRegistryClassMaintainer) (*types.MsgUpdateRegistryClassMaintainerResponse, error) {
	if err := k.updateRegistryClassMaintainer(ctx, msg.Signer, msg.RegistryClassId, msg.NewMaintainer, msg.Reason, msg.Memo, true); err != nil {
		return nil, err
	}
	return &types.MsgUpdateRegistryClassMaintainerResponse{}, nil
}

// GovUpdateRegistryClassMaintainer is a governance proposal endpoint that transfers a registry class
// to a new maintainer without the current maintainer's signature.
func (k msgServer) GovUpdateRegistryClassMaintainer(ctx context.Context, msg *types.MsgGovUpdateRegistryClassMaintainer) (*types.MsgGovUpdateRegistryClassMaintainerResponse, error) {
	if err := k.ValidateAuthority(msg.Authority); err != nil {
		return nil, err
	}
	if err := k.updateRegistryClassMaintainer(ctx, "", msg.RegistryClassId, msg.NewMaintainer, msg.Reason, msg.Memo, false); err != nil {
		return nil, err
	}
	return &types.MsgGovUpdateRegistryClassMaintainerResponse{}, nil
}

// UpdateParams is a governance proposal endpoint for updating the registry module's params,
// including the default role authorization policies.
func (k msgServer) UpdateParams(ctx context.Context, msg *types.MsgUpdateParams) (*types.MsgUpdateParamsResponse, error) {
	if err := k.ValidateAuthority(msg.Authority); err != nil {
		return nil, err
	}

	if err := k.SetParams(ctx, msg.Params); err != nil {
		return nil, err
	}

	k.EmitEvent(ctx, types.NewEventParamsUpdated(msg.Reason, msg.Memo))
	return &types.MsgUpdateParamsResponse{}, nil
}

// UnregisterNFT unregisters an NFT from the registry.
// This removes the entire registry entry and associated data for the specified key.
func (k msgServer) UnregisterNFT(ctx context.Context, msg *types.MsgUnregisterNFT) (*types.MsgUnregisterNFTResponse, error) {
	entry, err := k.GetRegistry(ctx, msg.Key)
	if err != nil {
		return nil, fmt.Errorf("could not get registry entry: %w", err)
	}
	if entry == nil {
		return nil, types.NewErrCodeRegistryNotFound(msg.Key.String())
	}

	if err = k.validateUnregisterSigner(ctx, entry, msg.Signer); err != nil {
		return nil, err
	}
	if entry.RegistryClassId != "" {
		if err = types.ValidateRequiredReason(msg.Reason); err != nil {
			return nil, err
		}
	}

	if err := k.deleteRegistry(ctx, msg.Key, msg.Reason, msg.Memo); err != nil {
		return nil, err
	}

	return &types.MsgUnregisterNFTResponse{}, nil
}

// validateUnregisterSigner checks that signer may unregister the entry. Unregistering removes every
// role at once, so for an entry with a registry class, anyone but the class maintainer could
// otherwise bypass the class's role policies by unregistering and re-registering with new roles.
//
//   - If the entry has a registry class, only that class's maintainer may unregister it.
//   - Otherwise, the signer must be a party that could register the NFT: for a Provenance Metadata
//     Scope, its value owner or one of its required data owners, and for other NFTs, the NFT owner.
//     Those parties can already associate a registry class they maintain with such an entry.
func (k msgServer) validateUnregisterSigner(ctx context.Context, entry *types.RegistryEntry, signer string) error {
	if entry.RegistryClassId != "" {
		// Fails closed rather than falling back to a weaker check.
		maintainer, err := k.registryClassMaintainer(ctx, entry)
		if err != nil {
			return err
		}
		if signer != maintainer {
			return types.NewErrCodeUnauthorized(
				fmt.Sprintf("signer %q is not the maintainer of registry class %q", signer, entry.RegistryClassId),
			)
		}
		return nil
	}

	return k.validateNFTOwnerOrScopeDataOwner(ctx, &entry.Key.AssetClassId, &entry.Key.NftId, signer)
}

// bulkRoleUpdatedEvents returns an EventRoleUpdated for each role that a bulk update changes on an
// existing entry, in the order the roles appear in the updated entry followed by the roles it removes.
// Signers are resolved against the entry before the update, like the other role-change paths, so a
// change made by an authority address, which bypasses the policies, reports no signers. The event's
// registry class is the entry's class after the update.
func (k msgServer) bulkRoleUpdatedEvents(ctx context.Context, orig, updated *types.RegistryEntry, signer, reason, memo string) ([]proto.Message, error) {
	var events []proto.Message
	addEvent := func(role types.RegistryRole, previous, current []string) error {
		signers, err := k.roleChangeSigners(ctx, orig, role, additions(previous, current), []string{signer})
		if err != nil {
			return err
		}
		events = append(events, types.NewEventRoleUpdated(updated.Key, updated.RegistryClassId, role, previous, current, signers, signer, reason, memo))
		return nil
	}

	for _, re := range updated.Roles {
		previous := orig.GetRoleAddrs(re.Role)
		if sameAddressSet(previous, re.Addresses) {
			continue
		}
		if err := addEvent(re.Role, previous, re.Addresses); err != nil {
			return nil, err
		}
	}
	for _, re := range orig.Roles {
		if len(updated.GetRoleAddrs(re.Role)) > 0 {
			continue
		}
		if err := addEvent(re.Role, re.Addresses, nil); err != nil {
			return nil, err
		}
	}
	return events, nil
}

// These are addresses with special access to the RegistryBulkUpdate endpoint.
var (
	authority1 = "pb1q3xhmqrjukjuhmccy4p6xza6q0uxwclled4wrf"
	authority2 = "tp1q3xhmqrjukjuhmccy4p6xza6q0uxwcll2xszpr"
)

// RegistryBulkUpdate registers, or updates, multiple NFTs in the registry.
// This creates multiple registry entries, or updates if one exists.
func (k msgServer) RegistryBulkUpdate(ctx context.Context, msg *types.MsgRegistryBulkUpdate) (*types.MsgRegistryBulkUpdateResponse, error) {
	isAuthority := msg.Signer == authority1 || msg.Signer == authority2

	/*
	 * Entries in a bulk update often share a registry class, so resolve each class's policies once.
	 * The cache is keyed by registry class id and asset class id, since resolution also checks that
	 * the class belongs to the entry's asset class.
	 */
	type roleAuthsKey struct{ registryClassID, assetClassID string }
	roleAuthsCache := make(map[roleAuthsKey]map[types.RegistryRole]types.RoleAuthorization)
	getRoleAuths := func(entry *types.RegistryEntry) (map[types.RegistryRole]types.RoleAuthorization, error) {
		cacheKey := roleAuthsKey{registryClassID: entry.RegistryClassId, assetClassID: entry.Key.AssetClassId}
		if roleAuths, ok := roleAuthsCache[cacheKey]; ok {
			return roleAuths, nil
		}
		roleAuths, err := k.roleAuthorizationsForEntry(ctx, entry)
		if err != nil {
			return nil, err
		}
		roleAuthsCache[cacheKey] = roleAuths
		return roleAuths, nil
	}

	for i, entry := range msg.Entries {
		// Validate that the NFT exists
		if err := k.ValidateNFTExists(ctx, &entry.Key.AssetClassId, &entry.Key.NftId); err != nil {
			return nil, fmt.Errorf("[%d]: %w", i, err)
		}

		// Get the original registry, so we know what we're updating.
		orig, err := k.GetRegistry(ctx, entry.Key)
		if err != nil {
			return nil, fmt.Errorf("could not get existing registry entry [%d]: %w", i, err)
		}

		/*
		 * The legacy authority1/authority2 bypass applies only to entries without a registry class.
		 * Once an entry has a registry class (or is being assigned one), all signer, class-change,
		 * and role-policy checks apply without exception.
		 */
		entryHasClass := entry.RegistryClassId != "" || (orig != nil && orig.RegistryClassId != "")
		bypassAuth := isAuthority && !entryHasClass

		/*
		 * Like RegisterNFT, a new entry may be created by the NFT owner, or by a scope's value owner or
		 * required data owner. Updating an existing entry still requires the NFT owner.
		 */
		if !bypassAuth {
			validateSigner := k.ValidateNFTOwner
			if orig == nil {
				validateSigner = k.validateNFTOwnerOrScopeDataOwner
			}
			if err = validateSigner(ctx, &entry.Key.AssetClassId, &entry.Key.NftId, msg.Signer); err != nil {
				return nil, fmt.Errorf("[%d]: %w", i, err)
			}
		}

		// If a registry class is referenced, it must exist and match this entry's asset class.
		if err = k.validateRegistryClassForEntry(ctx, entry.RegistryClassId, entry.Key.AssetClassId); err != nil {
			return nil, fmt.Errorf("[%d]: %w", i, err)
		}

		// A scope entry must be keyed by the scope's own specification to be created, or to be given
		// a registry class it doesn't already have.
		if orig == nil || (entry.RegistryClassId != "" && entry.RegistryClassId != orig.RegistryClassId) {
			if err = k.validateScopeAssetClass(ctx, entry.Key); err != nil {
				return nil, fmt.Errorf("[%d]: %w", i, err)
			}
		}

		// Changing or removing an existing entry's registry class requires that class's maintainer,
		// the same as unregistering it. Otherwise, the NFT owner could drop the class and then
		// unregister the entry or change its roles without the class's policies.
		if orig != nil && !bypassAuth {
			if err = k.validateRegistryClassChange(ctx, orig, entry.RegistryClassId, msg.Signer); err != nil {
				return nil, fmt.Errorf("[%d]: %w", i, err)
			}
			if orig.RegistryClassId != "" && orig.RegistryClassId != entry.RegistryClassId {
				if err = types.ValidateRequiredReason(msg.Reason); err != nil {
					return nil, fmt.Errorf("[%d]: %w", i, err)
				}
			}
		}

		// When updating an existing entry, validate each role change through the authorization
		// engine so that RegistryBulkUpdate cannot bypass the multi-party policies enforced by
		// GrantRole, RevokeRole, and SetRoles. Legacy authority addresses are exempt only for
		// classless entries (bypassAuth). New registrations (orig == nil) are treated like
		// RegisterNFT: initial role seeding is allowed for roles permitted by the entry's class.
		if orig != nil && !bypassAuth {
			roleAuths, err := getRoleAuths(orig)
			if err != nil {
				return nil, fmt.Errorf("[%d] could not get role authorizations: %w", i, err)
			}
			// Validate roles being set or changed to a new desired state. A role whose addresses are
			// unchanged is not a role change, so it needs no authorization.
			for _, roleEntry := range entry.Roles {
				if sameAddressSet(orig.GetRoleAddrs(roleEntry.Role), roleEntry.Addresses) {
					continue
				}
				// Pass only newly added addresses (not the full list) to match the semantics of
				// GrantRole / SetRoles, where ASSIGNMENT_NEW* policies are evaluated against
				// addresses that are incoming — not those already holding the role.
				newAddrs := additions(orig.GetRoleAddrs(roleEntry.Role), roleEntry.Addresses)
				if err := k.authorizeRoleChange(ctx, roleAuths, orig, roleEntry.Role, newAddrs, []string{msg.Signer}); err != nil {
					return nil, fmt.Errorf("[%d] unauthorized update for role %s: %w", i, roleEntry.Role.ShortString(), err)
				}
				if signers, serr := k.roleChangeSigners(ctx, orig, roleEntry.Role, newAddrs, []string{msg.Signer}); serr != nil {
					return nil, fmt.Errorf("[%d]: %w", i, serr)
				} else if signersUseMaintainer(signers) {
					if rerr := types.ValidateRequiredReason(msg.Reason); rerr != nil {
						return nil, fmt.Errorf("[%d]: %w", i, rerr)
					}
				}
			}
			// Validate roles being cleared (present in orig but absent from the new entry).
			for _, origRole := range orig.Roles {
				hasInNew := false
				for _, newRole := range entry.Roles {
					if newRole.Role == origRole.Role {
						hasInNew = true
						break
					}
				}
				if !hasInNew {
					if err := k.authorizeRoleChange(ctx, roleAuths, orig, origRole.Role, nil, []string{msg.Signer}); err != nil {
						return nil, fmt.Errorf("[%d] unauthorized removal of role %s: %w", i, origRole.Role.ShortString(), err)
					}
					if signers, serr := k.roleChangeSigners(ctx, orig, origRole.Role, nil, []string{msg.Signer}); serr != nil {
						return nil, fmt.Errorf("[%d]: %w", i, serr)
					} else if signersUseMaintainer(signers) {
						if rerr := types.ValidateRequiredReason(msg.Reason); rerr != nil {
							return nil, fmt.Errorf("[%d]: %w", i, rerr)
						}
					}
				}
			}
		}

		/*
		 * The entry must not have more than one address in a role its policies read with
		 * ASSIGNMENT_CURRENT. For class-governed entries, any newly seeded or modified role must
		 * also be permitted by the target registry class (so updating a classless entry while
		 * assigning a class cannot smuggle in roles that the class forbids).
		 */
		newRoleAuths, err := getRoleAuths(&entry)
		if err != nil {
			return nil, fmt.Errorf("[%d] could not get role authorizations: %w", i, err)
		}
		if entry.RegistryClassId != "" {
			for _, re := range entry.Roles {
				if orig != nil && sameAddressSet(orig.GetRoleAddrs(re.Role), re.Addresses) {
					continue
				}
				if _, ok := newRoleAuths[re.Role]; !ok {
					return nil, fmt.Errorf("[%d]: %w", i, roleNotAuthorizedByClassError(re.Role, entry.RegistryClassId))
				}
			}
		}
		if err = entry.ValidateSingleAddressRoles(types.SingleAddressRoles(newRoleAuths)); err != nil {
			return nil, fmt.Errorf("[%d]: %w", i, err)
		}

		// Store the registry.
		err = k.Registry.Set(ctx, entry.Key.CollKey(), entry)
		if err != nil {
			return nil, fmt.Errorf("error setting registry entry [%d]: %w", i, err)
		}

		// Create and emit all the needed events.
		grantEvents, revokeEvents := types.GetChangeEvents(orig, &entry)
		allEvents := make([]proto.Message, 0, 1+len(grantEvents)+len(revokeEvents))
		if orig == nil {
			// If it didn't exist before, it was just created, so use that event.
			allEvents = append(allEvents, types.NewEventNFTRegistered(entry.Key, msg.Reason, msg.Memo))
		} else {
			// Otherwise, it's an update, so we use that event.
			allEvents = append(allEvents, types.NewEventRegistryBulkUpdated(entry.Key, msg.Reason, msg.Memo))
		}
		// Add all the grant events.
		for _, tev := range grantEvents {
			allEvents = append(allEvents, tev)
		}
		// Add all the revoke events.
		for _, tev := range revokeEvents {
			allEvents = append(allEvents, tev)
		}
		if orig != nil {
			roleEvents, err := k.bulkRoleUpdatedEvents(ctx, orig, &entry, msg.Signer, msg.Reason, msg.Memo)
			if err != nil {
				return nil, fmt.Errorf("[%d]: %w", i, err)
			}
			allEvents = append(allEvents, roleEvents...)
		}
		k.EmitEvents(ctx, allEvents...)

		// And finally, charge for one registry creation.
		antewrapper.ConsumeMsg(sdk.UnwrapSDKContext(ctx), &types.MsgRegisterNFT{})
	}

	return &types.MsgRegistryBulkUpdateResponse{}, nil
}

// BatchSetRoles atomically sets roles across multiple registry entries in a single message.
// The outer message charges one flat fee; each additional item charges one MsgSetRoles fee.
func (k msgServer) BatchSetRoles(ctx context.Context, msg *types.MsgBatchSetRoles) (*types.MsgBatchSetRolesResponse, error) {
	sdkCtx := sdk.UnwrapSDKContext(ctx)
	for i, item := range msg.Items {
		if _, err := k.SetRoles(ctx, &types.MsgSetRoles{
			Signer:      msg.Signer,
			Key:         item.Key,
			RoleUpdates: item.RoleUpdates,
			Reason:      msg.Reason,
			Memo:        msg.Memo,
		}); err != nil {
			return nil, fmt.Errorf("[%d]: %w", i, err)
		}
		if i > 0 {
			antewrapper.ConsumeMsg(sdkCtx, &types.MsgSetRoles{})
		}
	}
	return &types.MsgBatchSetRolesResponse{}, nil
}

// BatchProposeRoleChange atomically proposes role changes across multiple registry entries in a
// single message. The outer message charges one flat fee; each additional item charges one
// MsgProposeRoleChange fee.
func (k msgServer) BatchProposeRoleChange(ctx context.Context, msg *types.MsgBatchProposeRoleChange) (*types.MsgBatchProposeRoleChangeResponse, error) {
	sdkCtx := sdk.UnwrapSDKContext(ctx)
	results := make([]types.BatchProposeRoleChangeResult, len(msg.Items))
	for i, item := range msg.Items {
		id, applied, err := k.ProposeRoleChangeWithMetadata(ctx, msg.Signer, item.Key, item.RoleUpdates, msg.Reason, msg.Memo)
		if err != nil {
			return nil, fmt.Errorf("[%d]: %w", i, err)
		}
		results[i] = types.BatchProposeRoleChangeResult{
			Key:      item.Key,
			ChangeId: id,
			Applied:  applied,
		}
		if i > 0 {
			antewrapper.ConsumeMsg(sdkCtx, &types.MsgProposeRoleChange{})
		}
	}
	return &types.MsgBatchProposeRoleChangeResponse{Results: results}, nil
}

// BatchApproveRoleChange atomically approves multiple pending role changes in a single message.
// The outer message charges one flat fee; each additional change_id charges one
// MsgApproveRoleChange fee.
func (k msgServer) BatchApproveRoleChange(ctx context.Context, msg *types.MsgBatchApproveRoleChange) (*types.MsgBatchApproveRoleChangeResponse, error) {
	sdkCtx := sdk.UnwrapSDKContext(ctx)
	results := make([]types.BatchApproveRoleChangeResult, len(msg.ChangeIds))
	for i, changeID := range msg.ChangeIds {
		applied, expired, err := k.ApproveRoleChangeWithMetadata(ctx, msg.Signer, changeID, msg.Reason, msg.Memo)
		if err != nil {
			return nil, fmt.Errorf("[%d]: %w", i, err)
		}
		results[i] = types.BatchApproveRoleChangeResult{
			ChangeId: changeID,
			Applied:  applied,
			Expired:  expired,
		}
		if i > 0 {
			antewrapper.ConsumeMsg(sdkCtx, &types.MsgApproveRoleChange{})
		}
	}
	return &types.MsgBatchApproveRoleChangeResponse{Results: results}, nil
}
