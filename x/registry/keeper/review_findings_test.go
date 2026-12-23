package keeper_test

import (
	"math"
	"strings"
	"time"

	"cosmossdk.io/collections"

	abci "github.com/cometbft/cometbft/abci/types"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/provenance-io/provenance/x/registry/keeper"
	"github.com/provenance-io/provenance/x/registry/types"
)

// TestRegistryBulkUpdate_UnchangedPolicyRoleNeedsNoAuthorization verifies that a bulk update that
// keeps a policy-governed role unchanged does not need that role's authorization.
func (s *KeeperTestSuite) TestRegistryBulkUpdate_UnchangedPolicyRoleNeedsNoAuthorization() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	key := s.setupSingleAddressClass()
	controller, servicer := s.user2, genAddr()
	roles := []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{controller}},
		{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{servicer}},
	}
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, roles, singleAddressClassID))

	bulkUpdate := func(roles ...types.RolesEntry) error {
		return s.runTx(func(ctx sdk.Context) error {
			_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
				Signer:  s.user1,
				Entries: []types.RegistryEntry{{Key: key, Roles: roles, RegistryClassId: singleAddressClassID}},
			})
			return err
		})
	}

	originator := types.RolesEntry{Role: types.RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{s.user1}}
	require.NoError(bulkUpdate(roles[1], roles[0], originator),
		"the NFT owner can change a role without a policy while keeping the SERVICER unchanged")

	newServicer := types.RolesEntry{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{genAddr()}}
	err := bulkUpdate(roles[0], newServicer, originator)
	require.ErrorContains(err, "unauthorized update for role SERVICER", "changing the SERVICER still needs its policy")
}

// TestEngine_AnyRequirementToleratesUnresolvableRole verifies that a role that cannot be resolved does
// not stop another role from satisfying a REQUIRED_ANY requirement, and that it is not skipped as unset.
func (s *KeeperTestSuite) TestEngine_AnyRequirementToleratesUnresolvableRole() {
	require := s.Require()
	maintainer := &types.RoleAssignment{
		RoleSelector: &types.RoleAssignment_RegistryClassRole{RegistryClassRole: types.RegistryClassRole_REGISTRY_CLASS_ROLE_MAINTAINER},
		Assignment:   types.Assignment_ASSIGNMENT_CURRENT,
	}
	controller := registryRoleAssignment(types.RegistryRole_REGISTRY_ROLE_CONTROLLER, types.Assignment_ASSIGNMENT_CURRENT)
	policy := func(sigType types.SignatureType, roles ...*types.RoleAssignment) types.RoleAuthorization {
		return types.RoleAuthorization{
			Role: types.RegistryRole_REGISTRY_ROLE_SERVICER,
			Authorizations: []*types.Authorization{{
				Signatures: []*types.SignatureRequirement{{Type: sigType, Roles: roles}},
			}},
		}
	}
	// The entry has no registry class, so the maintainer cannot be resolved.
	entry := s.engineEntry([]types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user1}},
	})
	k := s.app.RegistryKeeper

	for _, sigType := range []types.SignatureType{types.SignatureType_SIGNATURE_TYPE_REQUIRED_ANY, types.SignatureType_SIGNATURE_TYPE_REQUIRED_ANY_IF_SET} {
		require.NoError(k.ValidateRoleChangeAuthorization(s.ctx, policy(sigType, maintainer, controller), entry, nil, []string{s.user1}),
			"%s: the controller satisfies the requirement", sigType)
		require.ErrorContains(k.ValidateRoleChangeAuthorization(s.ctx, policy(sigType, maintainer, controller), entry, nil, []string{s.user2}),
			"registry class", "%s: without the controller, the maintainer error is returned", sigType)
	}
	require.Error(k.ValidateRoleChangeAuthorization(s.ctx, policy(types.SignatureType_SIGNATURE_TYPE_REQUIRED_ANY_IF_SET, maintainer), entry, nil, []string{s.user1}),
		"an unresolvable role is not skipped as unset")
}

// TestEngine_MissingPolicyPartsFailClosed verifies that missing parts of a policy never authorize a
// change, even when the policy was not validated first.
func (s *KeeperTestSuite) TestEngine_MissingPolicyPartsFailClosed() {
	controller := registryRoleAssignment(types.RegistryRole_REGISTRY_ROLE_CONTROLLER, types.Assignment_ASSIGNMENT_CURRENT)
	entry := s.engineEntry([]types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user1}},
	})
	path := func(reqs ...*types.SignatureRequirement) []*types.Authorization {
		return []*types.Authorization{{Signatures: reqs}}
	}
	ifSet := func(roles ...*types.RoleAssignment) *types.SignatureRequirement {
		return &types.SignatureRequirement{Type: types.SignatureType_SIGNATURE_TYPE_REQUIRED_ALL_IF_SET, Roles: roles}
	}

	tests := []struct {
		name  string
		paths []*types.Authorization
	}{
		{name: "nil path", paths: []*types.Authorization{nil}},
		{name: "path without requirements", paths: path()},
		{name: "nil requirement", paths: path(nil)},
		{name: "nil role assignment", paths: path(ifSet(nil))},
		{name: "nil role priority", paths: path(ifSet(&types.RoleAssignment{
			RoleSelector: &types.RoleAssignment_RolePriority{},
			Assignment:   types.Assignment_ASSIGNMENT_CURRENT,
		}))},
		{name: "nil role priority entry", paths: path(ifSet(&types.RoleAssignment{
			RoleSelector: &types.RoleAssignment_RolePriority{RolePriority: &types.RolePriority{Entries: []*types.RolePriorityEntry{nil}}},
			Assignment:   types.Assignment_ASSIGNMENT_CURRENT,
		}))},
	}

	for _, tc := range tests {
		s.Run(tc.name, func() {
			policy := types.RoleAuthorization{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Authorizations: tc.paths}
			var err error
			s.Require().NotPanics(func() {
				err = s.app.RegistryKeeper.ValidateRoleChangeAuthorization(s.ctx, policy, entry, nil, []string{s.user1})
			})
			s.Require().ErrorIs(err, types.ErrUnauthorized)

			// The same policy with a satisfiable path appended still authorizes the change.
			policy.Authorizations = append(policy.Authorizations, path(ifSet(controller))...)
			s.Require().NoError(s.app.RegistryKeeper.ValidateRoleChangeAuthorization(s.ctx, policy, entry, nil, []string{s.user1}))
		})
	}
}

// pendingChangeFor stores a pending change for key that proposes user2 as CONTROLLER.
func (s *KeeperTestSuite) pendingChangeFor(key *types.RegistryKey, expiresAt time.Time) types.PendingRoleChange {
	roleUpdates := []types.RoleUpdate{{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user2}}}
	change := types.PendingRoleChange{
		Id:          types.NewPendingRoleChangeID(key, roleUpdates),
		Key:         key,
		RoleUpdates: roleUpdates,
		Proposer:    s.user1,
		ExpiresAt:   expiresAt,
	}
	s.Require().NoError(s.app.RegistryKeeper.SetPendingRoleChange(s.ctx, change))
	return change
}

func (s *KeeperTestSuite) entryIndexIDs() []string {
	var ids []string
	err := s.app.RegistryKeeper.PendingRoleChangesByEntry.Walk(s.ctx, nil,
		func(key collections.Pair[collections.Pair[string, string], string]) (bool, error) {
			ids = append(ids, key.K2())
			return false, nil
		})
	s.Require().NoError(err)
	return ids
}

// TestPendingRoleChangesByEntryIndex verifies that pending changes are found, and removed, through the
// registry entry index.
func (s *KeeperTestSuite) TestPendingRoleChangesByEntryIndex() {
	require := s.Require()
	k := s.app.RegistryKeeper
	key1 := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: "index-nft-1"}
	key2 := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: "index-nft-2"}
	for _, key := range []*types.RegistryKey{key1, key2} {
		require.NoError(k.CreateRegistry(s.ctx, key, nil, ""))
	}
	change1 := s.pendingChangeFor(key1, time.Time{})
	change2 := s.pendingChangeFor(key2, time.Time{})
	require.ElementsMatch([]string{change1.Id, change2.Id}, s.entryIndexIDs())

	changes, _, err := k.GetPendingRoleChanges(s.ctx, nil, key1)
	require.NoError(err)
	require.Equal([]types.PendingRoleChange{change1}, changes)

	all, _, err := k.GetPendingRoleChanges(s.ctx, nil, nil)
	require.NoError(err)
	require.Len(all, 2)

	require.NoError(k.DeleteRegistry(s.ctx, key1))
	gone, err := k.GetPendingRoleChange(s.ctx, change1.Id)
	require.NoError(err)
	require.Nil(gone, "unregistering an entry removes its pending change")
	require.Equal([]string{change2.Id}, s.entryIndexIDs())

	require.NoError(k.RemovePendingRoleChange(s.ctx, change2.Id))
	require.Empty(s.entryIndexIDs())
}

// TestSetPendingRoleChange_ReplacesIndexEntries verifies that storing a change again with a different
// expiry does not leave its old expiration index entry behind.
func (s *KeeperTestSuite) TestSetPendingRoleChange_ReplacesIndexEntries() {
	key := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}
	change := s.pendingChangeFor(key, s.ctx.BlockTime().Add(time.Hour))
	change.ExpiresAt = s.ctx.BlockTime().Add(2 * time.Hour)
	s.Require().NoError(s.app.RegistryKeeper.SetPendingRoleChange(s.ctx, change))

	var keys []collections.Pair[int64, string]
	s.Require().NoError(s.app.RegistryKeeper.PendingRoleChangeExpirations.Walk(s.ctx, nil,
		func(key collections.Pair[int64, string]) (bool, error) {
			keys = append(keys, key)
			return false, nil
		}))
	s.Require().Equal([]collections.Pair[int64, string]{collections.Join(change.ExpiresAt.UnixNano(), change.Id)}, keys)
	s.Require().Equal([]string{change.Id}, s.entryIndexIDs())
}

// TestPruneExpiredPendingRoleChanges_IndexEdgeCases verifies that pruning removes a stale expiration
// index entry without emitting an event, and that an expiry too far in the future for UnixNano is not
// treated as already expired.
func (s *KeeperTestSuite) TestPruneExpiredPendingRoleChanges_IndexEdgeCases() {
	require := s.Require()
	k := s.app.RegistryKeeper
	now := s.ctx.BlockTime()

	farFuture := s.pendingChangeFor(&types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: "far-future"},
		time.Date(3000, 1, 1, 0, 0, 0, 0, time.UTC))
	stale := collections.Join(now.Add(-time.Hour).UnixNano(), "no-such-change")
	require.NoError(k.PendingRoleChangeExpirations.Set(s.ctx, stale))

	ctx := s.ctx.WithEventManager(sdk.NewEventManager())
	pruned, err := k.PruneExpiredPendingRoleChanges(ctx, 10)
	require.NoError(err)
	require.Equal(1, pruned, "only the stale index entry is processed")
	require.Empty(ctx.EventManager().Events(), "a stale index entry emits no event")

	has, err := k.PendingRoleChangeExpirations.Has(s.ctx, stale)
	require.NoError(err)
	require.False(has, "the stale index entry is removed")

	change, err := k.GetPendingRoleChange(s.ctx, farFuture.Id)
	require.NoError(err)
	require.NotNil(change, "a change expiring after the year 2262 is not pruned")
	has, err = k.PendingRoleChangeExpirations.Has(s.ctx, collections.Join(int64(math.MaxInt64), farFuture.Id))
	require.NoError(err)
	require.True(has, "its expiry is clamped to the largest index time")
}

// TestAssociateRegistryClass_EventAndNotFound verifies that associating a registry class emits
// EventRegistryClassAssociated, and that a missing entry is reported by its full key.
func (s *KeeperTestSuite) TestAssociateRegistryClass_EventAndNotFound() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	maintainer := genAddr()
	key := s.setupClassChangeEntry(maintainer, s.user1)

	ctx := s.ctx.WithEventManager(sdk.NewEventManager())
	_, err := msgServer.AssociateRegistryClass(ctx, &types.MsgAssociateRegistryClass{
		Signer: maintainer, Key: key, RegistryClassId: "class-b", Reason: "migrate-class", Memo: "deal-123",
	})
	require.NoError(err)
	expEvent, err := sdk.TypedEventToEvent(types.NewEventRegistryClassAssociated(key, "class-b", "class-a", maintainer, "migrate-class", "deal-123"))
	require.NoError(err)
	require.Equal(sdk.Events{expEvent}, ctx.EventManager().Events())

	missing := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: "missing-nft"}
	_, err = msgServer.AssociateRegistryClass(s.ctx, &types.MsgAssociateRegistryClass{
		Signer: maintainer, Key: missing, RegistryClassId: "class-b",
	})
	require.ErrorContains(err, missing.String())
}

// TestEngine_ReportsEveryFailedRequirement verifies that a failed authorization path reports every
// signature requirement that failed, not just the first.
func (s *KeeperTestSuite) TestEngine_ReportsEveryFailedRequirement() {
	require := s.Require()
	controller, servicer := genAddr(), genAddr()
	entry := s.engineEntry([]types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{controller}},
		{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{servicer}},
	})
	requireAll := func(role types.RegistryRole) *types.SignatureRequirement {
		return &types.SignatureRequirement{
			Type:  types.SignatureType_SIGNATURE_TYPE_REQUIRED_ALL,
			Roles: []*types.RoleAssignment{registryRoleAssignment(role, types.Assignment_ASSIGNMENT_CURRENT)},
		}
	}
	policy := types.RoleAuthorization{
		Role: types.RegistryRole_REGISTRY_ROLE_SERVICER,
		Authorizations: []*types.Authorization{{
			Description: "controller, servicer and originator",
			Signatures: []*types.SignatureRequirement{
				requireAll(types.RegistryRole_REGISTRY_ROLE_CONTROLLER),
				requireAll(types.RegistryRole_REGISTRY_ROLE_SERVICER),
				requireAll(types.RegistryRole_REGISTRY_ROLE_ORIGINATOR),
			},
		}},
	}

	err := s.app.RegistryKeeper.ValidateRoleChangeAuthorization(s.ctx, policy, entry, nil, []string{servicer})
	require.ErrorIs(err, types.ErrUnauthorized)
	require.ErrorContains(err, `signature requirement 0: unauthorized access: missing required signature for "`+controller+`"`)
	require.NotContains(err.Error(), "signature requirement 1:", "the satisfied requirement is not reported")
	require.ErrorContains(err, "signature requirement 2: unauthorized access: required role resolved to no addresses")
}

// TestEngine_ReportsEveryFailedRoleInRequiredAll verifies that REQUIRED_ALL and REQUIRED_ALL_IF_SET
// report every failing role in a requirement, and every missing address for *_ALL assignments.
func (s *KeeperTestSuite) TestEngine_ReportsEveryFailedRoleInRequiredAll() {
	require := s.Require()
	controller, servicer, custodian1, custodian2, newServicer := genAddr(), genAddr(), genAddr(), genAddr(), genAddr()
	entry := s.engineEntry([]types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{controller}},
		{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{servicer}},
		{Role: types.RegistryRole_REGISTRY_ROLE_CUSTODIAN, Addresses: []string{custodian1, custodian2}},
	})
	policy := types.RoleAuthorization{
		Role: types.RegistryRole_REGISTRY_ROLE_SERVICER,
		Authorizations: []*types.Authorization{{
			Description: "all roles",
			Signatures: []*types.SignatureRequirement{{
				Type: types.SignatureType_SIGNATURE_TYPE_REQUIRED_ALL_IF_SET,
				Roles: []*types.RoleAssignment{
					registryRoleAssignment(types.RegistryRole_REGISTRY_ROLE_CONTROLLER, types.Assignment_ASSIGNMENT_CURRENT),
					registryRoleAssignment(types.RegistryRole_REGISTRY_ROLE_SERVICER, types.Assignment_ASSIGNMENT_CURRENT),
					registryRoleAssignment(types.RegistryRole_REGISTRY_ROLE_CUSTODIAN, types.Assignment_ASSIGNMENT_CURRENT_ALL),
					registryRoleAssignment(types.RegistryRole_REGISTRY_ROLE_SERVICER, types.Assignment_ASSIGNMENT_NEW),
				},
			}},
		}},
	}

	err := s.app.RegistryKeeper.ValidateRoleChangeAuthorization(s.ctx, policy, entry, []string{newServicer}, []string{servicer})
	require.ErrorIs(err, types.ErrUnauthorized)
	require.ErrorContains(err, `missing required signature for "`+controller+`"`)
	require.NotContains(err.Error(), servicer, "the satisfied role is not reported")
	require.ErrorContains(err, custodian1)
	require.ErrorContains(err, custodian2)
	require.ErrorContains(err, `missing required signature for "`+newServicer+`"`)
}

// TestUpdateRegistryClassMaintainer_RejectsSameMaintainerDifferentCase verifies that transferring a
// registry class to the current maintainer with different bech32 casing is rejected.
func (s *KeeperTestSuite) TestUpdateRegistryClassMaintainer_RejectsSameMaintainerDifferentCase() {
	maintainer := genAddr()
	s.Require().NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, types.RegistryClass{
		RegistryClassId: "case-maintainer-class",
		AssetClassId:    s.validNFTClass.Id,
		Maintainer:      maintainer,
	}))

	err := s.app.RegistryKeeper.UpdateRegistryClassMaintainer(s.ctx, "", "case-maintainer-class", strings.ToUpper(maintainer))
	s.Require().ErrorIs(err, types.ErrInvalidField)
	s.Require().ErrorContains(err, "is already the maintainer")
}

// roleUpdatedEvents returns the EventRoleUpdated events in events.
func (s *KeeperTestSuite) roleUpdatedEvents(events sdk.Events) []*types.EventRoleUpdated {
	var out []*types.EventRoleUpdated
	for _, e := range events {
		if e.Type != "provenance.registry.v1.EventRoleUpdated" {
			continue
		}
		msg, err := sdk.ParseTypedEvent(abci.Event(e))
		s.Require().NoError(err)
		out = append(out, msg.(*types.EventRoleUpdated))
	}
	return out
}

// TestRegistryBulkUpdate_EmitsRoleUpdated verifies that a bulk update emits EventRoleUpdated for each
// role it changes or removes on an existing entry, and none for a new entry.
func (s *KeeperTestSuite) TestRegistryBulkUpdate_EmitsRoleUpdated() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	key := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}
	controller, servicer, newServicer, originator := genAddr(), genAddr(), genAddr(), genAddr()

	bulkUpdate := func(roles ...types.RolesEntry) []*types.EventRoleUpdated {
		ctx := s.ctx.WithEventManager(sdk.NewEventManager())
		_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
			Signer:  s.user1,
			Entries: []types.RegistryEntry{{Key: key, Roles: roles}},
		})
		require.NoError(err)
		return s.roleUpdatedEvents(ctx.EventManager().Events())
	}

	require.Empty(bulkUpdate(
		types.RolesEntry{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{controller}},
		types.RolesEntry{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{servicer}},
		types.RolesEntry{Role: types.RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{originator}},
	), "creating an entry emits no EventRoleUpdated, like MsgRegisterNFT")

	// Keep CONTROLLER, replace SERVICER, and remove ORIGINATOR.
	events := bulkUpdate(
		types.RolesEntry{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{controller}},
		types.RolesEntry{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{newServicer}},
	)
	ownerSigner := []types.RoleSigner{types.NewNFTOwnerSigner(s.user1)}
	require.Equal([]*types.EventRoleUpdated{
		types.NewEventRoleUpdated(key, "", types.RegistryRole_REGISTRY_ROLE_SERVICER,
			[]string{servicer}, []string{newServicer}, ownerSigner, s.user1, "", ""),
		types.NewEventRoleUpdated(key, "", types.RegistryRole_REGISTRY_ROLE_ORIGINATOR,
			[]string{originator}, []string{}, ownerSigner, s.user1, "", ""),
	}, events)
}
