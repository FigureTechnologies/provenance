package keeper

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"cosmossdk.io/collections"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/query"

	"github.com/provenance-io/provenance/x/registry/types"
)

// GetPendingRoleChange returns the pending role change for the given id, or nil if none exists.
func (k Keeper) GetPendingRoleChange(ctx context.Context, id string) (*types.PendingRoleChange, error) {
	change, err := k.PendingRoleChanges.Get(ctx, id)
	if err != nil {
		if errors.Is(err, collections.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &change, nil
}

// SetPendingRoleChange stores a pending role change and its index entries: one by registry entry,
// and one by expiration when it has one. Index entries for a previously stored version of the change
// are replaced, so they cannot be left behind.
func (k Keeper) SetPendingRoleChange(ctx context.Context, change types.PendingRoleChange) error {
	prev, err := k.GetPendingRoleChange(ctx, change.Id)
	if err != nil {
		return err
	}
	if prev != nil {
		if err = k.removePendingRoleChangeIndexes(ctx, *prev); err != nil {
			return err
		}
	}
	if err = k.PendingRoleChanges.Set(ctx, change.Id, change); err != nil {
		return err
	}
	if change.Key != nil {
		if err = k.PendingRoleChangesByEntry.Set(ctx, pendingRoleChangeByEntryKey(change)); err != nil {
			return err
		}
	}
	if change.ExpiresAt.IsZero() {
		return nil
	}
	return k.PendingRoleChangeExpirations.Set(ctx, pendingRoleChangeExpirationKey(change))
}

// RemovePendingRoleChange deletes a pending role change, and its index entries, by id.
func (k Keeper) RemovePendingRoleChange(ctx context.Context, id string) error {
	change, err := k.GetPendingRoleChange(ctx, id)
	if err != nil {
		return err
	}
	if change != nil {
		if err = k.removePendingRoleChangeIndexes(ctx, *change); err != nil {
			return err
		}
	}
	return k.PendingRoleChanges.Remove(ctx, id)
}

// removePendingRoleChangeIndexes deletes the index entries for a stored pending role change.
func (k Keeper) removePendingRoleChangeIndexes(ctx context.Context, change types.PendingRoleChange) error {
	if change.Key != nil {
		if err := k.PendingRoleChangesByEntry.Remove(ctx, pendingRoleChangeByEntryKey(change)); err != nil {
			return err
		}
	}
	if change.ExpiresAt.IsZero() {
		return nil
	}
	return k.PendingRoleChangeExpirations.Remove(ctx, pendingRoleChangeExpirationKey(change))
}

// pendingRoleChangeByEntryKey returns the registry entry index key for a pending role change.
func pendingRoleChangeByEntryKey(change types.PendingRoleChange) collections.Pair[collections.Pair[string, string], string] {
	return collections.Join(change.Key.CollKey(), change.Id)
}

// pendingRoleChangeExpirationKey returns the expiration index key for a pending role change.
func pendingRoleChangeExpirationKey(change types.PendingRoleChange) collections.Pair[int64, string] {
	return collections.Join(expirationIndexTime(change.ExpiresAt), change.Id)
}

var (
	minIndexTime = time.Unix(0, math.MinInt64)
	maxIndexTime = time.Unix(0, math.MaxInt64)
)

// expirationIndexTime returns t as unix nanoseconds for the expiration index. Times outside the
// range of an int64 are clamped to it, since UnixNano would wrap them around and sort them on the
// wrong side of the current block time.
func expirationIndexTime(t time.Time) int64 {
	switch {
	case t.Before(minIndexTime):
		return math.MinInt64
	case t.After(maxIndexTime):
		return math.MaxInt64
	default:
		return t.UnixNano()
	}
}

// PruneExpiredPendingRoleChanges removes up to limit pending role changes whose expiration is at
// or before the current block time, emitting EventRoleChangeExpired for each. It returns the number
// of index entries processed. Any expired changes beyond limit are removed in a later block.
func (k Keeper) PruneExpiredPendingRoleChanges(ctx context.Context, limit int) (int, error) {
	blockTime := sdk.UnwrapSDKContext(ctx).BlockTime()
	iter, err := k.PendingRoleChangeExpirations.Iterate(ctx,
		collections.NewPrefixUntilPairRange[int64, string](expirationIndexTime(blockTime)))
	if err != nil {
		return 0, err
	}
	var keys []collections.Pair[int64, string]
	for ; iter.Valid() && len(keys) < limit; iter.Next() {
		key, kerr := iter.Key()
		if kerr != nil {
			return 0, errors.Join(kerr, iter.Close())
		}
		keys = append(keys, key)
	}
	if err = iter.Close(); err != nil {
		return 0, err
	}

	for _, key := range keys {
		/*
		 * Remove the index entry itself, even if it no longer matches a stored change, so a stale
		 * entry cannot be processed again in every later block.
		 */
		if err = k.PendingRoleChangeExpirations.Remove(ctx, key); err != nil {
			return 0, err
		}
		change, gerr := k.GetPendingRoleChange(ctx, key.K2())
		if gerr != nil {
			return 0, gerr
		}
		if change == nil || !change.IsExpired(blockTime) {
			continue
		}
		if err = k.removeExpiredPendingRoleChange(ctx, change.Id); err != nil {
			return 0, err
		}
	}
	return len(keys), nil
}

// removeExpiredPendingRoleChange deletes an expired pending role change and emits EventRoleChangeExpired.
func (k Keeper) removeExpiredPendingRoleChange(ctx context.Context, changeID string) error {
	if err := k.RemovePendingRoleChange(ctx, changeID); err != nil {
		return err
	}
	k.EmitEvent(ctx, types.NewEventRoleChangeExpired(changeID))
	return nil
}

// removeSupersededPendingRoleChange deletes a superseded pending role change and emits EventRoleChangeSuperseded.
func (k Keeper) removeSupersededPendingRoleChange(ctx context.Context, changeID string) error {
	if err := k.RemovePendingRoleChange(ctx, changeID); err != nil {
		return err
	}
	k.EmitEvent(ctx, types.NewEventRoleChangeSuperseded(changeID))
	return nil
}

// maxPendingRoleChangesRemovedWithEntry is the maximum number of pending role changes removed when their
// registry entry is unregistered. There is no limit on how many can be open for an entry, so without this,
// someone could open enough of them that the entry can't be unregistered within the gas limit.
const maxPendingRoleChangesRemovedWithEntry = 50

// removePendingRoleChangesForEntry removes pending role changes for an entry that is being unregistered. If
// there are too many to remove, it makes sure that the rest are superseded, so that their approvals can't
// be used if the NFT is registered again. Those are removed when they expire.
func (k Keeper) removePendingRoleChangesForEntry(ctx context.Context, key *types.RegistryKey) error {
	page := &query.PageRequest{Limit: maxPendingRoleChangesRemovedWithEntry}
	pending, pageResp, err := k.GetPendingRoleChanges(ctx, page, key)
	if err != nil {
		return fmt.Errorf("could not get pending role changes to remove: %w", err)
	}
	for _, change := range pending {
		if err = k.RemovePendingRoleChange(ctx, change.Id); err != nil {
			return fmt.Errorf("could not remove pending role change %s: %w", change.Id, err)
		}
	}
	if len(pageResp.NextKey) == 0 {
		return nil
	}
	count, err := k.registrationCount(ctx, key)
	if err != nil {
		return err
	}
	return k.Registrations.Set(ctx, key.CollKey(), count+1)
}

// registrationCount returns the value in Registrations for a key, or zero if it doesn't have one.
func (k Keeper) registrationCount(ctx context.Context, key *types.RegistryKey) (uint64, error) {
	count, err := k.Registrations.Get(ctx, key.CollKey())
	if err != nil && !errors.Is(err, collections.ErrNotFound) {
		return 0, fmt.Errorf("could not get registration count: %w", err)
	}
	return count, nil
}

// baseHash returns the hash that a pending change with the given role updates has if it is opened now.
func (k Keeper) baseHash(ctx context.Context, entry *types.RegistryEntry, roleUpdates []types.RoleUpdate) ([]byte, error) {
	count, err := k.registrationCount(ctx, entry.Key)
	if err != nil {
		return nil, err
	}
	return types.NewPendingRoleChangeBaseHash(entry, roleUpdates, count), nil
}

// resetBaseHash sets the change's base hash using the current state.
func (k Keeper) resetBaseHash(ctx context.Context, change *types.PendingRoleChange) error {
	entry, err := k.GetRegistry(ctx, change.Key)
	if err != nil {
		return err
	}
	if entry == nil {
		return types.NewErrCodeRegistryNotFound(change.Key.String())
	}
	change.BaseHash, err = k.baseHash(ctx, entry, change.RoleUpdates)
	return err
}

// isSuperseded reports whether the holders of the change's roles are different than when it was opened, or
// its entry (nil if there isn't one) was unregistered since then.
func (k Keeper) isSuperseded(ctx context.Context, entry *types.RegistryEntry, change *types.PendingRoleChange) (bool, error) {
	if entry == nil {
		return true, nil
	}
	current, err := k.baseHash(ctx, entry, change.RoleUpdates)
	if err != nil {
		return false, err
	}
	return !bytes.Equal(current, change.BaseHash), nil
}

// GetPendingRoleChanges returns the pending role changes, optionally filtered to a single registry
// key. Without a key, results are paginated over the change-id keyspace. With a key, they are read
// from the registry entry index and paginated over that entry's change ids.
func (k Keeper) GetPendingRoleChanges(ctx context.Context, pagination *query.PageRequest, key *types.RegistryKey) ([]types.PendingRoleChange, *query.PageResponse, error) {
	if key == nil {
		return query.CollectionPaginate(ctx, k.PendingRoleChanges, pagination,
			func(_ string, change types.PendingRoleChange) (types.PendingRoleChange, error) {
				return change, nil
			},
		)
	}

	return query.CollectionPaginate(ctx, k.PendingRoleChangesByEntry, pagination,
		func(indexKey collections.Pair[collections.Pair[string, string], string], _ collections.NoValue) (types.PendingRoleChange, error) {
			change, err := k.PendingRoleChanges.Get(ctx, indexKey.K2())
			if err != nil {
				return types.PendingRoleChange{}, fmt.Errorf("could not get pending role change %q: %w", indexKey.K2(), err)
			}
			return change, nil
		},
		query.WithCollectionPaginationPairPrefix[collections.Pair[string, string], string](key.CollKey()),
	)
}

// EvaluateRoleChange performs a read-only authorization check of a desired-state role-change batch
// against the supplied approvers, returning the first affected role's authorization error (or nil if
// every affected role's policy is satisfied). It writes no state and is the basis for the
// ValidateRoleChange dry-run query.
func (k Keeper) EvaluateRoleChange(ctx context.Context, key *types.RegistryKey, roleUpdates []types.RoleUpdate, approvers []string) error {
	entry, err := k.GetRegistry(ctx, key)
	if err != nil {
		return err
	}
	if entry == nil {
		return types.NewErrCodeRegistryNotFound(key.String())
	}

	roleAuths, err := k.roleAuthorizationsForEntry(ctx, entry)
	if err != nil {
		return err
	}
	desired := withRoleUpdates(*entry, roleUpdates)
	if err = k.validateSingleAddressRoles(ctx, &desired); err != nil {
		return err
	}
	for _, update := range roleUpdates {
		newAddrs := additions(entry.GetRoleAddrs(update.Role), update.Addresses)
		if err := k.authorizeRoleChange(ctx, roleAuths, entry, update.Role, newAddrs, approvers); err != nil {
			return err
		}
	}
	return nil
}

// ProposeRoleChange opens (or re-uses) a pending role change for a batch of desired-state role
// updates and records the proposer's approval. If the accumulated approvals already satisfy every
// affected role's policy, the change is applied immediately. Returns the change id and whether it
// was applied.
//
// Any party that could approve the change may open it, including one that would be assigned a role. That is
// safe because a pending change does not block others: several can be open for the same role, and the
// first to be fully approved is applied, which supersedes the rest.
func (k Keeper) ProposeRoleChange(ctx context.Context, proposer string, key *types.RegistryKey, roleUpdates []types.RoleUpdate) (string, bool, error) {
	return k.ProposeRoleChangeWithMetadata(ctx, proposer, key, roleUpdates, "", "")
}

// ProposeRoleChangeWithMetadata is like ProposeRoleChange but also records an audit reason and an
// optional cross-reference memo on the pending change and emitted events.
func (k Keeper) ProposeRoleChangeWithMetadata(ctx context.Context, proposer string, key *types.RegistryKey, roleUpdates []types.RoleUpdate, reason, memo string) (string, bool, error) {
	ctx = withPolicyCache(ctx)
	reason, memo = blankToEmpty(reason), blankToEmpty(memo)
	entry, err := k.GetRegistry(ctx, key)
	if err != nil {
		return "", false, err
	}
	if entry == nil {
		return "", false, types.NewErrCodeRegistryNotFound(key.String())
	}

	id := types.NewPendingRoleChangeID(key, roleUpdates)
	blockTime := sdk.UnwrapSDKContext(ctx).BlockTime()

	change, err := k.GetPendingRoleChange(ctx, id)
	if err != nil {
		return "", false, err
	}
	if change != nil && change.IsExpired(blockTime) {
		/*
		 * The same role updates were proposed before, but that pending change has expired and has
		 * not been pruned yet. Remove it and open a new pending change in its place, so approvals
		 * recorded before the expiry cannot be used.
		 */
		if err = k.removeExpiredPendingRoleChange(ctx, change.Id); err != nil {
			return "", false, err
		}
		change = nil
	}
	if change != nil {
		// Approvals from before the roles changed cannot be used either.
		superseded, err := k.isSuperseded(ctx, entry, change)
		if err != nil {
			return "", false, err
		}
		if superseded {
			if err = k.removeSupersededPendingRoleChange(ctx, change.Id); err != nil {
				return "", false, err
			}
			change = nil
		}
	}

	// Reject a change that could never be applied, so approvals cannot accumulate on it.
	if err = k.validateRoleChangeCanApply(ctx, entry, roleUpdates); err != nil {
		return "", false, err
	}

	// If the signer is acting solely as REGISTRY_CLASS_ROLE_MAINTAINER for any affected role,
	// require a non-blank reason upfront so a maintainer cannot open a reason-less proposal that
	// would later block non-maintainer approvers.
	if k.signerNeedsMaintainerReasonPerRole(ctx, entry, roleUpdates, proposer) {
		if err = types.ValidateRequiredReason(reason); err != nil {
			return "", false, err
		}
	}

	if change == nil {
		newChange := &types.PendingRoleChange{
			Id:          id,
			Key:         key,
			RoleUpdates: roleUpdates,
			Proposer:    proposer,
			Reason:      reason,
			Memo:        memo,
		}
		if newChange.BaseHash, err = k.baseHash(ctx, entry, roleUpdates); err != nil {
			return "", false, err
		}
		// Set expiry if the module params configure one.
		if expiry := k.policyParams(ctx).PendingChangeExpiry; expiry > 0 {
			newChange.ExpiresAt = blockTime.Add(expiry)
		}
		// Only open a new pending change when the proposer could actually contribute a valid approval to
		// at least one affected role, so that unrelated accounts cannot fill state with them.
		eligible, err := k.approverEligible(ctx, entry, newChange, proposer)
		if err != nil {
			return "", false, err
		}
		if !eligible {
			return "", false, types.NewErrCodeUnauthorized(
				"proposer " + proposer + " is not eligible to approve any affected role",
			)
		}
		change = newChange
		k.EmitEvent(ctx, types.NewEventRoleChangeProposed(change))
	}

	applied, err := k.recordApprovalAndMaybeApply(ctx, entry, change, proposer, reason, memo)
	if err != nil {
		return "", false, err
	}
	return id, applied, nil
}

// ApproveRoleChange records an approval on an existing pending role change and applies it if the
// accumulated approvals now satisfy the role's policy.
func (k Keeper) ApproveRoleChange(ctx context.Context, approver string, changeID string) (*types.MsgApproveRoleChangeResponse, error) {
	return k.ApproveRoleChangeWithMetadata(ctx, approver, changeID, "", "")
}

// ApproveRoleChangeWithMetadata is like ApproveRoleChange but also records an audit reason and an
// optional cross-reference memo.
//
// An expired or superseded change is removed without recording the approval, and no error is returned.
// Returning an error would roll back the removal in a real transaction, leaving the record in place.
func (k Keeper) ApproveRoleChangeWithMetadata(ctx context.Context, approver, changeID, reason, memo string) (*types.MsgApproveRoleChangeResponse, error) {
	ctx = withPolicyCache(ctx)
	reason, memo = blankToEmpty(reason), blankToEmpty(memo)
	change, err := k.GetPendingRoleChange(ctx, changeID)
	if err != nil {
		return nil, err
	}
	if change == nil {
		return nil, types.NewErrCodePendingChangeNotFound(changeID)
	}

	if change.IsExpired(sdk.UnwrapSDKContext(ctx).BlockTime()) {
		if err = k.removeExpiredPendingRoleChange(ctx, changeID); err != nil {
			return nil, err
		}
		return &types.MsgApproveRoleChangeResponse{Expired: true}, nil
	}

	entry, err := k.GetRegistry(ctx, change.Key)
	if err != nil {
		return nil, err
	}
	superseded, err := k.isSuperseded(ctx, entry, change)
	if err != nil {
		return nil, err
	}
	if superseded {
		if err = k.removeSupersededPendingRoleChange(ctx, changeID); err != nil {
			return nil, err
		}
		return &types.MsgApproveRoleChangeResponse{Superseded: true}, nil
	}

	/*
	 * The policies or other roles may have changed since the proposal so that the change can no longer
	 * be applied. Report that instead of silently recording an approval that can never take effect. The
	 * change stays pending until its proposer cancels it or it expires.
	 */
	if err = k.validateRoleChangeCanApply(ctx, entry, change.RoleUpdates); err != nil {
		return nil, fmt.Errorf("pending role change %s can no longer be applied; cancel it and propose a new one: %w", changeID, err)
	}

	// If the approver is acting solely as REGISTRY_CLASS_ROLE_MAINTAINER for any affected role,
	// require a non-blank reason on their approval message.
	if k.signerNeedsMaintainerReasonPerRole(ctx, entry, change.RoleUpdates, approver) {
		if err = types.ValidateRequiredReason(reason); err != nil {
			return nil, err
		}
	}

	applied, err := k.recordApprovalAndMaybeApply(ctx, entry, change, approver, reason, memo)
	if err != nil {
		return nil, err
	}
	return &types.MsgApproveRoleChangeResponse{Applied: applied}, nil
}

// validateRoleChangeCanApply returns an error if the role updates could never be applied to the entry,
// no matter who approves them: either the resulting entry would have more than one address in a role
// its policies read with ASSIGNMENT_CURRENT, or some affected role's policy cannot be satisfied even
// if every address the policy references approves.
func (k Keeper) validateRoleChangeCanApply(ctx context.Context, entry *types.RegistryEntry, roleUpdates []types.RoleUpdate) error {
	desired := withRoleUpdates(*entry, roleUpdates)
	if err := k.validateSingleAddressRoles(ctx, &desired); err != nil {
		return err
	}

	roleAuths, err := k.roleAuthorizationsForEntry(ctx, entry)
	if err != nil {
		return err
	}
	for _, update := range roleUpdates {
		roleAuth, ok := roleAuths[update.Role]
		if !ok {
			if entry.RegistryClassId != "" {
				return roleNotAuthorizedByClassError(update.Role, entry.RegistryClassId)
			}
			if len(k.GetNFTOwner(ctx, &entry.Key.AssetClassId, &entry.Key.NftId)) == 0 {
				return types.NewErrCodeUnauthorized(
					"role " + update.Role.ShortString() + " has no authorization policy and the NFT has no owner to approve the change",
				)
			}
			continue
		}

		newAddrs := additions(entry.GetRoleAddrs(update.Role), update.Addresses)
		approvers := slices.Sorted(maps.Keys(k.CollectPolicyApprovers(ctx, roleAuth, entry, newAddrs)))
		if err = k.ValidateRoleChangeAuthorization(ctx, roleAuth, entry, newAddrs, approvers); err != nil {
			return fmt.Errorf("the change to role %s can never be approved: %w", update.Role.ShortString(), err)
		}
	}
	return nil
}

// signerNeedsMaintainerReasonPerRole reports whether signer is the maintainer of entry's registry
// class and, for at least one role in roleUpdates, is eligible to approve that role ONLY via a
// REGISTRY_CLASS_ROLE_MAINTAINER selector (not via any non-maintainer selector on that same role).
// Checking per role ensures that a multi-role batch cannot bypass upfront reason validation just
// because the maintainer also holds a normal role on a different role in the batch.
func (k Keeper) signerNeedsMaintainerReasonPerRole(ctx context.Context, entry *types.RegistryEntry, roleUpdates []types.RoleUpdate, signer string) bool {
	if entry == nil || entry.RegistryClassId == "" {
		return false
	}
	maintainer, err := k.registryClassMaintainer(ctx, entry)
	if err != nil || signer != maintainer {
		return false
	}
	roleAuths, err := k.roleAuthorizationsForEntry(ctx, entry)
	if err != nil {
		return false
	}
	for _, update := range roleUpdates {
		roleAuth, ok := roleAuths[update.Role]
		if !ok {
			continue
		}
		newAddrs := additions(entry.GetRoleAddrs(update.Role), update.Addresses)
		viaMaintainer := false
		viaOther := false
		for _, auth := range roleAuth.Authorizations {
			if auth == nil {
				continue
			}
			for _, req := range auth.Signatures {
				if req == nil {
					continue
				}
				for _, ra := range req.Roles {
					if ra == nil {
						continue
					}
					addrs, _, rerr := k.resolveRoleAssignmentAddresses(ctx, entry, ra, newAddrs)
					if rerr != nil || !slices.Contains(addrs, signer) {
						continue
					}
					if _, isClassRole := ra.RoleSelector.(*types.RoleAssignment_RegistryClassRole); isClassRole {
						viaMaintainer = true
					} else {
						viaOther = true
					}
				}
			}
		}
		if viaMaintainer && !viaOther {
			return true
		}
	}
	return false
}

// recordApprovalAndMaybeApply adds approver to the change's approval set, evaluates the role's
// authorization policy against the accumulated approvals, and either applies and removes the
// change (returns true) or persists the updated change (returns false).
//
// Approvals from addresses that are not eligible under any affected role's policy are silently
// ignored without mutating the pending change (including its audit reason and memo).
func (k Keeper) recordApprovalAndMaybeApply(ctx context.Context, entry *types.RegistryEntry, change *types.PendingRoleChange, approver, reason, memo string) (bool, error) {
	eligible, err := k.approverEligible(ctx, entry, change, approver)
	if err != nil {
		return false, err
	}
	if !eligible {
		return false, nil
	}

	maintainer := ""
	if entry.RegistryClassId != "" {
		if m, merr := k.registryClassMaintainer(ctx, entry); merr == nil {
			maintainer = m
		}
	}
	isMaintainer := maintainer != "" && approver == maintainer

	/*
	 * A maintainer who already approved without a reason (e.g. as the holder of another role) can
	 * approve again to supply one, so that a maintainer-authorized path can complete.
	 */
	addsMaintainerReason := isMaintainer && reason != "" && change.MaintainerReasonFrom(maintainer) == ""
	alreadyApproved := slices.Contains(change.Approvals, approver)
	if !alreadyApproved {
		change.Approvals = append(change.Approvals, approver)
		k.EmitEvent(ctx, types.NewEventRoleChangeApproved(change.Id, approver, reason, memo))
	}
	if !alreadyApproved || addsMaintainerReason {
		if change.Reason == "" {
			change.Reason = reason
		}
		if change.Memo == "" {
			change.Memo = memo
		}
	}
	if addsMaintainerReason {
		change.MaintainerReason = reason
		change.MaintainerReasonBy = maintainer
	}

	satisfied, err := k.pendingChangeSatisfied(ctx, entry, change)
	if err != nil {
		return false, err
	}
	if !satisfied {
		if err := k.SetPendingRoleChange(ctx, *change); err != nil {
			return false, err
		}
		return false, nil
	}

	// Collect satisfying signers for every role. When the maintainer has not given a reason, prefer a
	// satisfied non-maintainer path if one exists. If a role can only be satisfied via
	// REGISTRY_CLASS_ROLE_MAINTAINER without the maintainer's own reason:
	//   - If the current signer IS the class maintainer, fail with "reason is required".
	//   - Otherwise (a non-maintainer supplied this approval), do not fail their transaction; keep
	//     the change pending with their approval recorded until either a non-maintainer path is
	//     completed or the maintainer supplies a reason.
	missingMaintainerReason := change.MaintainerReasonFrom(maintainer) == ""
	roleAuths, err := k.roleAuthorizationsForEntry(ctx, entry)
	if err != nil {
		return false, err
	}
	roleSigners := make([][]types.RoleSigner, len(change.RoleUpdates))
	for i, update := range change.RoleUpdates {
		newAddrs := additions(entry.GetRoleAddrs(update.Role), update.Addresses)
		var signers []types.RoleSigner
		if roleAuth, ok := roleAuths[update.Role]; ok {
			signers = k.collectSatisfyingSigners(ctx, roleAuth, entry, newAddrs, change.Approvals, missingMaintainerReason)
		} else {
			signers, err = k.roleChangeSigners(ctx, entry, update.Role, newAddrs, change.Approvals)
			if err != nil {
				return false, err
			}
		}
		if signersUseMaintainer(signers) && missingMaintainerReason {
			if isMaintainer {
				return false, types.ValidateRequiredReason(reason)
			}
			if err := k.SetPendingRoleChange(ctx, *change); err != nil {
				return false, err
			}
			return false, nil
		}
		roleSigners[i] = signers
	}

	if err := k.applyPendingChange(ctx, entry, change, roleSigners); err != nil {
		return false, err
	}
	if err := k.RemovePendingRoleChange(ctx, change.Id); err != nil {
		return false, err
	}
	applied := *change
	if slices.ContainsFunc(roleSigners, signersUseMaintainer) {
		applied.Reason = change.MaintainerReason
	}
	k.EmitEvent(ctx, types.NewEventRoleChangeApplied(&applied))
	return true, nil
}

// blankToEmpty returns s, or an empty string if s only has whitespace.
func blankToEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return s
}

// approverEligible reports whether approver could contribute to satisfying any of the change's
// role-update gates: for a policy-governed role they must be one of the policy's referenced
// addresses, and for a non-policy role they must own the NFT (the legacy fallback).
func (k Keeper) approverEligible(ctx context.Context, entry *types.RegistryEntry, change *types.PendingRoleChange, approver string) (bool, error) {
	roleAuths, err := k.roleAuthorizationsForEntry(ctx, entry)
	if err != nil {
		return false, err
	}
	for _, update := range change.RoleUpdates {
		roleAuth, ok := roleAuths[update.Role]
		if !ok {
			if entry.RegistryClassId != "" {
				continue
			}
			// Non-policy role on a classless entry: only the NFT owner can satisfy the fallback.
			if k.ValidateNFTOwner(ctx, &change.Key.AssetClassId, &change.Key.NftId, approver) == nil {
				return true, nil
			}
			continue
		}

		newAddrs := additions(entry.GetRoleAddrs(update.Role), update.Addresses)
		if k.CollectPolicyApprovers(ctx, roleAuth, entry, newAddrs)[approver] {
			return true, nil
		}
	}
	return false, nil
}

// pendingChangeSatisfied reports whether the accumulated approvals satisfy every affected role's
// authorization policy. A role with no policy falls back to NFT ownership: at least one approver
// must own the NFT. The change applies only when all role updates are satisfied (atomic gate).
func (k Keeper) pendingChangeSatisfied(ctx context.Context, entry *types.RegistryEntry, change *types.PendingRoleChange) (bool, error) {
	roleAuths, err := k.roleAuthorizationsForEntry(ctx, entry)
	if err != nil {
		return false, err
	}
	for _, update := range change.RoleUpdates {
		roleAuth, ok := roleAuths[update.Role]
		if !ok {
			if entry.RegistryClassId != "" {
				return false, nil
			}
			// Legacy fallback on a classless entry: at least one approver must own the NFT.
			if !k.anyApproverOwnsNFT(ctx, change) {
				return false, nil
			}
			continue
		}

		// Only addresses being newly added to the role are relevant for ASSIGNMENT_NEW checks.
		newAddrs := additions(entry.GetRoleAddrs(update.Role), update.Addresses)
		if k.ValidateRoleChangeAuthorization(ctx, roleAuth, entry, newAddrs, change.Approvals) != nil {
			return false, nil
		}
	}
	return true, nil
}

// anyApproverOwnsNFT reports whether any accumulated approver owns the change's NFT.
func (k Keeper) anyApproverOwnsNFT(ctx context.Context, change *types.PendingRoleChange) bool {
	for _, approver := range change.Approvals {
		if k.ValidateNFTOwner(ctx, &change.Key.AssetClassId, &change.Key.NftId, approver) == nil {
			return true
		}
	}
	return false
}

// sameAddressSet reports whether a and b contain the same addresses, ignoring order.
func sameAddressSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	return len(additions(a, b)) == 0 && len(additions(b, a)) == 0
}

// additions returns the addresses in desired that are not already present in current.
func additions(current, desired []string) []string {
	if len(current) == 0 {
		return desired
	}
	have := make(map[string]bool, len(current))
	for _, a := range current {
		have[a] = true
	}
	var added []string
	for _, a := range desired {
		if !have[a] {
			added = append(added, a)
		}
	}
	return added
}

// applyPendingChange applies the batch of role updates as a single atomic desired-state set and
// emits an EventRoleUpdated per role using the accumulated approvals as the authorizing signer set
// and the change's original proposer as the proposer. A role authorized by the registry class
// maintainer reports the maintainer's own reason.
// before is the pre-mutation entry, captured for previous addresses and signer resolution.
func (k Keeper) applyPendingChange(ctx context.Context, before *types.RegistryEntry, change *types.PendingRoleChange, roleSigners [][]types.RoleSigner) error {
	if err := k.SetRoles(ctx, change.Key, change.RoleUpdates); err != nil {
		return err
	}
	for i, update := range change.RoleUpdates {
		reason := change.Reason
		if signersUseMaintainer(roleSigners[i]) {
			reason = change.MaintainerReason
		}
		if err := k.emitRoleUpdated(ctx, before, update.Role, roleSigners[i], change.Proposer, reason, change.Memo); err != nil {
			return err
		}
	}
	return nil
}
