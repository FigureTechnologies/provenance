package types

import (
	"fmt"
)

// NewEventNFTRegistered returns a new EventNFTRegistered.
func NewEventNFTRegistered(key *RegistryKey, reason, memo string) *EventNFTRegistered {
	return &EventNFTRegistered{
		NftId:        key.NftId,
		AssetClassId: key.AssetClassId,
		Reason:       reason,
		Memo:         memo,
	}
}

// NewEventRoleGranted returns a new EventRoleGranted.
func NewEventRoleGranted(key *RegistryKey, role RegistryRole, addrs []string) *EventRoleGranted {
	return &EventRoleGranted{
		NftId:        key.NftId,
		AssetClassId: key.AssetClassId,
		Role:         role.ShortString(),
		Addresses:    addrs,
	}
}

// NewEventRoleRevoked returns a new EventRoleRevoked.
func NewEventRoleRevoked(key *RegistryKey, role RegistryRole, addrs []string) *EventRoleRevoked {
	return &EventRoleRevoked{
		NftId:        key.NftId,
		AssetClassId: key.AssetClassId,
		Role:         role.ShortString(),
		Addresses:    addrs,
	}
}

// NewEventNFTUnregistered returns a new EventNFTUnregistered.
func NewEventNFTUnregistered(key *RegistryKey, signer, reason, memo string) *EventNFTUnregistered {
	return &EventNFTUnregistered{
		NftId:        key.NftId,
		AssetClassId: key.AssetClassId,
		Signer:       signer,
		Reason:       reason,
		Memo:         memo,
	}
}

// NewEventRegistryBulkUpdated returns a new EventRegistryBulkUpdated.
func NewEventRegistryBulkUpdated(key *RegistryKey, reason, memo string) *EventRegistryBulkUpdated {
	return &EventRegistryBulkUpdated{
		NftId:        key.NftId,
		AssetClassId: key.AssetClassId,
		Reason:       reason,
		Memo:         memo,
	}
}

// NewEventRoleChangeProposed returns a new EventRoleChangeProposed.
func NewEventRoleChangeProposed(change *PendingRoleChange) *EventRoleChangeProposed {
	return &EventRoleChangeProposed{
		NftId:        change.Key.NftId,
		AssetClassId: change.Key.AssetClassId,
		ChangeId:     change.Id,
		Proposer:     change.Proposer,
		Reason:       change.Reason,
		Memo:         change.Memo,
	}
}

// NewEventRoleChangeApproved returns a new EventRoleChangeApproved.
func NewEventRoleChangeApproved(changeID, approver, reason, memo string) *EventRoleChangeApproved {
	return &EventRoleChangeApproved{
		ChangeId: changeID,
		Approver: approver,
		Reason:   reason,
		Memo:     memo,
	}
}

// NewEventRoleChangeApplied returns a new EventRoleChangeApplied.
func NewEventRoleChangeApplied(change *PendingRoleChange) *EventRoleChangeApplied {
	return &EventRoleChangeApplied{
		NftId:        change.Key.NftId,
		AssetClassId: change.Key.AssetClassId,
		ChangeId:     change.Id,
		Reason:       change.Reason,
		Memo:         change.Memo,
	}
}

// NewEventRoleChangeCancelled returns a new EventRoleChangeCancelled.
func NewEventRoleChangeCancelled(changeID, cancelledBy, reason, memo string) *EventRoleChangeCancelled {
	return &EventRoleChangeCancelled{
		ChangeId:    changeID,
		CancelledBy: cancelledBy,
		Reason:      reason,
		Memo:        memo,
	}
}

// NewEventRoleChangeExpired returns a new EventRoleChangeExpired.
func NewEventRoleChangeExpired(changeID string) *EventRoleChangeExpired {
	return &EventRoleChangeExpired{ChangeId: changeID}
}

// NewEventRoleChangeSuperseded returns a new EventRoleChangeSuperseded.
func NewEventRoleChangeSuperseded(changeID string) *EventRoleChangeSuperseded {
	return &EventRoleChangeSuperseded{ChangeId: changeID}
}

// NewEventRegistryClassCreated returns a new EventRegistryClassCreated.
func NewEventRegistryClassCreated(class *RegistryClass, reason, memo string) *EventRegistryClassCreated {
	return &EventRegistryClassCreated{
		RegistryClassId: class.RegistryClassId,
		AssetClassId:    class.AssetClassId,
		Maintainer:      class.Maintainer,
		Reason:          reason,
		Memo:            memo,
	}
}

// NewEventRegistryClassUpdated returns a new EventRegistryClassUpdated.
func NewEventRegistryClassUpdated(class *RegistryClass, reason, memo string) *EventRegistryClassUpdated {
	return &EventRegistryClassUpdated{
		RegistryClassId: class.RegistryClassId,
		Maintainer:      class.Maintainer,
		Reason:          reason,
		Memo:            memo,
	}
}

// NewEventRegistryClassMaintainerUpdated returns a new EventRegistryClassMaintainerUpdated.
func NewEventRegistryClassMaintainerUpdated(registryClassID, previousMaintainer, newMaintainer, reason, memo string) *EventRegistryClassMaintainerUpdated {
	return &EventRegistryClassMaintainerUpdated{
		RegistryClassId:    registryClassID,
		PreviousMaintainer: previousMaintainer,
		NewMaintainer:      newMaintainer,
		Reason:             reason,
		Memo:               memo,
	}
}

// NewEventRegistryClassAssociated returns a new EventRegistryClassAssociated.
func NewEventRegistryClassAssociated(key *RegistryKey, registryClassID, previousRegistryClassID, signer, reason, memo string) *EventRegistryClassAssociated {
	return &EventRegistryClassAssociated{
		NftId:                   key.NftId,
		AssetClassId:            key.AssetClassId,
		RegistryClassId:         registryClassID,
		PreviousRegistryClassId: previousRegistryClassID,
		Signer:                  signer,
		Reason:                  reason,
		Memo:                    memo,
	}
}

// NewEventParamsUpdated returns a new EventParamsUpdated.
func NewEventParamsUpdated(reason, memo string) *EventParamsUpdated {
	return &EventParamsUpdated{
		Reason: reason,
		Memo:   memo,
	}
}

// NewEventRoleUpdated returns a new EventRoleUpdated describing the full state transition for a
// single role, including the addresses before and after, the signers that authorized it, the
// address that proposed it, and any audit reason and cross-reference memo.
func NewEventRoleUpdated(key *RegistryKey, registryClassID string, role RegistryRole, previousAddrs, currentAddrs []string, signers []RoleSigner, proposer, reason, memo string) *EventRoleUpdated {
	return &EventRoleUpdated{
		NftId:             key.NftId,
		AssetClassId:      key.AssetClassId,
		RegistryClassId:   registryClassID,
		Role:              role.ShortString(),
		Addresses:         currentAddrs,
		PreviousAddresses: previousAddrs,
		Signers:           signers,
		Proposer:          proposer,
		Reason:            reason,
		Memo:              memo,
	}
}

// NewNFTOwnerSigner returns the RoleSigner describing the legacy NFT-owner authorization path, where
// the NFT owner's signature alone authorizes a role change for a role with no configured policy.
func NewNFTOwnerSigner(owner string) RoleSigner {
	return RoleSigner{
		Role:       NftRole_NFT_ROLE_NFT_OWNER.String(),
		Assignment: Assignment_ASSIGNMENT_CURRENT.String(),
		Addresses:  []string{owner},
	}
}

// GetChangeEvents gets all the events that represent the changes from oldReg to newReg.
// Panics if they have different keys (unless oldReg or newReg is nil).
func GetChangeEvents(oldReg, newReg *RegistryEntry) ([]*EventRoleGranted, []*EventRoleRevoked) {
	if oldReg == nil {
		if newReg == nil {
			// Nothing to compare, nothing to return.
			return nil, nil
		}
		// All we have is a newReg, so everything is being granted.
		granted := make([]*EventRoleGranted, len(newReg.Roles))
		for i, entry := range newReg.Roles {
			granted[i] = NewEventRoleGranted(newReg.Key, entry.Role, entry.Addresses)
		}
		return granted, nil
	}

	if newReg == nil {
		// There's only an oldReg, so all roles are being revoked.
		revoked := make([]*EventRoleRevoked, len(oldReg.Roles))
		for i, entry := range oldReg.Roles {
			revoked[i] = NewEventRoleRevoked(oldReg.Key, entry.Role, entry.Addresses)
		}
		return nil, revoked
	}

	// We have both and oldReg and newReg.
	// Panic if they have different keys, since we don't know what's actually going on.
	if !oldReg.Key.Equals(newReg.Key) {
		panic(fmt.Errorf("old registry key %q does not equal new registry key %q", oldReg.Key, newReg.Key))
	}

	// Identify all of the grants being made.
	var granted []*EventRoleGranted
	for _, newEntry := range newReg.Roles {
		oldAddrs := oldReg.GetRoleAddrs(newEntry.Role)
		var newAddrs []string
		if len(oldAddrs) == 0 {
			// If there aren't any addresses already listed for this role, they're all new.
			newAddrs = newEntry.Addresses
		} else {
			// Some addresses already have this role, find just the new ones.
			oldAddrsMap := toStringMap(oldAddrs)
			for _, newAddr := range newEntry.Addresses {
				if !oldAddrsMap[newAddr] {
					newAddrs = append(newAddrs, newAddr)
				}
			}
		}

		// If we found new addresses, create grant events for them.
		if len(newAddrs) > 0 {
			granted = append(granted, NewEventRoleGranted(newReg.Key, newEntry.Role, newAddrs))
		}
	}

	// Identify all the revokes being done.
	var revoked []*EventRoleRevoked
	for _, oldEntry := range oldReg.Roles {
		newAddrs := newReg.GetRoleAddrs(oldEntry.Role)
		var oldAddrs []string
		if len(newAddrs) == 0 {
			// If there aren't any addresses for this role in the updated registry, they're all being revoked.
			oldAddrs = oldEntry.Addresses
		} else {
			// Some addresses keep this role, find just the ones that were removed.
			newAddrsMap := toStringMap(newAddrs)
			for _, oldAddr := range oldEntry.Addresses {
				if !newAddrsMap[oldAddr] {
					oldAddrs = append(oldAddrs, oldAddr)
				}
			}
		}

		// If we found some addresses that were removed, create revoke events for them.
		if len(oldAddrs) > 0 {
			revoked = append(revoked, NewEventRoleRevoked(oldReg.Key, oldEntry.Role, oldAddrs))
		}
	}

	return granted, revoked
}

// toStringMap returns a map with an entry for each of the provided values.
func toStringMap(vals []string) map[string]bool {
	rv := make(map[string]bool, len(vals))
	for _, val := range vals {
		rv[val] = true
	}
	return rv
}
