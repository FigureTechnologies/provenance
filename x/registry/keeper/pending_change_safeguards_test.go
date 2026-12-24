package keeper_test

import (
	"strings"

	"github.com/google/uuid"

	storetypes "cosmossdk.io/store/types"

	abci "github.com/cometbft/cometbft/abci/types"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/provenance-io/provenance/internal/antewrapper"
	metadatatypes "github.com/provenance-io/provenance/x/metadata/types"
	"github.com/provenance-io/provenance/x/registry/types"
)

const (
	roleController = types.RegistryRole_REGISTRY_ROLE_CONTROLLER
	roleLienOwner  = types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER
	roleServicer   = types.RegistryRole_REGISTRY_ROLE_SERVICER
	roleSPForENote = types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_ENOTE
	roleSPForLien  = types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_LIEN
)

func rolesEntry(role types.RegistryRole, addrs ...string) types.RolesEntry {
	return types.RolesEntry{Role: role, Addresses: addrs}
}

// typedEvents returns the events of type T emitted while running fn.
func typedEvents[T any](s *ParticipantRolePoliciesAcceptanceTestSuite, fn func()) []T {
	orig := s.ctx
	defer func() { s.ctx = orig }()
	s.ctx = s.ctx.WithEventManager(sdk.NewEventManager())
	fn()
	var rv []T
	for _, event := range s.ctx.EventManager().Events() {
		msg, err := sdk.ParseTypedEvent(abci.Event(event))
		if err != nil {
			continue // Not every event is a typed event.
		}
		if typed, ok := msg.(T); ok {
			rv = append(rv, typed)
		}
	}
	return rv
}

// TestCompetingChanges verifies that anyone who could approve a change can open it, that this does not
// hinder anyone else, and that the first change to be fully approved supersedes the others.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) TestCompetingChanges() {
	seller, lienOwner, buyer, otherBuyer, outsider := genAddr(), genAddr(), genAddr(), genAddr(), genAddr()
	key := s.registerWithRoles("competing", []types.RolesEntry{
		rolesEntry(roleController, seller), rolesEntry(roleLienOwner, lienOwner),
	})
	err := s.proposeErr(key, outsider, roleController, []string{buyer}, "")
	s.Require().ErrorIs(err, types.ErrUnauthorized, "a party with no part in the change")

	// The seller and lien owner are different, and the buyer opens one change for both roles.
	sale, err := s.msgServer.ProposeRoleChange(s.ctx, &types.MsgProposeRoleChange{
		Signer: buyer, Key: key,
		RoleUpdates: []types.RoleUpdate{
			{Role: roleController, Addresses: []string{buyer}},
			{Role: roleLienOwner, Addresses: []string{buyer}},
		},
	})
	s.Require().NoError(err)
	otherSale, applied := s.propose(key, otherBuyer, roleController, []string{otherBuyer})
	s.Require().False(applied)
	unwanted, applied := s.propose(key, outsider, roleController, []string{outsider})
	s.Require().False(applied)

	s.Require().False(s.approve(sale.ChangeId, seller))
	s.Require().True(s.approve(sale.ChangeId, lienOwner))

	for _, id := range []string{otherSale, unwanted} {
		events := typedEvents[*types.EventRoleChangeSuperseded](s, func() {
			resp, err := s.msgServer.ApproveRoleChange(s.ctx, &types.MsgApproveRoleChange{Signer: buyer, ChangeId: id})
			s.Require().NoError(err)
			s.Require().Equal(&types.MsgApproveRoleChangeResponse{Superseded: true}, resp)
		})
		s.Require().Equal([]*types.EventRoleChangeSuperseded{{ChangeId: id}}, events)
	}
	s.Require().Equal([]string{buyer}, s.roleAddresses(key, roleController))
	changes, _, err := s.registryKeeper.GetPendingRoleChanges(s.ctx, nil, key)
	s.Require().NoError(err)
	s.Require().Empty(changes)
}

// TestSupersededChangeIsReplacedOrLeftOut verifies that proposing a superseded change again starts over
// without its approvals, and that genesis export leaves superseded changes out.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) TestSupersededChangeIsReplacedOrLeftOut() {
	seller, buyer, newOwner := genAddr(), genAddr(), genAddr()
	key := s.registerWithRoles("replaced", []types.RolesEntry{rolesEntry(roleController, seller)})
	id, _ := s.propose(key, buyer, roleController, []string{buyer})
	s.Require().Len(s.registryKeeper.ExportGenesis(s.ctx).PendingRoleChanges, 1)

	s.Require().NoError(s.registryKeeper.SetRoles(s.ctx, key, []types.RoleUpdate{{Role: roleController, Addresses: []string{newOwner}}}))
	s.Require().Empty(s.registryKeeper.ExportGenesis(s.ctx).PendingRoleChanges)

	newID, applied := s.propose(key, newOwner, roleController, []string{buyer})
	s.Require().Equal(id, newID)
	s.Require().False(applied, "the buyer's earlier approval must not count")

	genesis := s.registryKeeper.ExportGenesis(s.ctx)
	s.Require().NoError(genesis.Validate())
	s.Require().Len(genesis.PendingRoleChanges, 1)
	genesis.PendingRoleChanges[0].BaseHash = nil
	s.registryKeeper.InitGenesis(s.ctx, genesis)
	s.Require().True(s.approve(id, buyer), "an imported change can still be applied")
}

// TestUnregisterWithManyPendingChanges verifies that the cost of unregistering an entry is bounded however
// many changes are open for it, and that none of them can apply if the NFT is registered again.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) TestUnregisterWithManyPendingChanges() {
	seller := genAddr()
	roles := []types.RolesEntry{rolesEntry(roleController, seller)}
	open := func(name string, count int) (*types.RegistryKey, map[string]string, uint64) {
		key := s.registerWithRoles(name, roles)
		proposers := make(map[string]string, count)
		for range count {
			addr := genAddr()
			id, applied := s.propose(key, addr, roleController, []string{addr})
			s.Require().False(applied)
			proposers[id] = addr
		}
		ctx := s.ctx.WithGasMeter(storetypes.NewInfiniteGasMeter())
		s.Require().NoError(s.registryKeeper.DeleteRegistry(ctx, key))
		return key, proposers, ctx.GasMeter().GasConsumed()
	}

	_, _, gas100 := open("many-100", 100)
	key, proposers, gas400 := open("many-400", 400)
	s.T().Logf("gas to unregister with 100 changes: %d, with 400: %d", gas100, gas400)
	s.Require().InDelta(gas100, gas400, 20_000)
	s.Require().Less(gas400, antewrapper.TxGasLimit/2)

	s.Require().NoError(s.registryKeeper.CreateRegistry(s.ctx, key, roles, exampleClassID))
	left, _, err := s.registryKeeper.GetPendingRoleChanges(s.ctx, nil, key)
	s.Require().NoError(err)
	s.Require().NotEmpty(left)
	s.Require().Empty(s.registryKeeper.ExportGenesis(s.ctx).PendingRoleChanges)
	for _, change := range left {
		resp, err := s.msgServer.ApproveRoleChange(s.ctx, &types.MsgApproveRoleChange{Signer: seller, ChangeId: change.Id})
		s.Require().NoError(err)
		s.Require().True(resp.Superseded, "change by %s", proposers[change.Id])
	}
	s.Require().Equal([]string{seller}, s.roleAddresses(key, roleController))
}

// TestMaintainerReasonIsKept verifies that a change authorized by the maintainer reports the
// maintainer's own reason, whatever the other parties give.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) TestMaintainerReasonIsKept() {
	for _, tc := range []struct{ name, otherReason string }{
		{name: "other text", otherReason: "counterparty-text"},
		{name: "whitespace", otherReason: "   "},
		{name: "none", otherReason: ""},
	} {
		s.Run(tc.name, func() {
			controller, buyer := genAddr(), genAddr()
			key := s.registerWithRoles(uuid.NewString(), []types.RolesEntry{rolesEntry(roleController, controller)})
			id, applied := s.proposeWithReason(key, s.maintainer, roleController, []string{buyer}, "foreclosure:notice-42")
			s.Require().False(applied)

			var updated []*types.EventRoleUpdated
			appliedEvents := typedEvents[*types.EventRoleChangeApplied](s, func() {
				updated = typedEvents[*types.EventRoleUpdated](s, func() {
					cacheCtx, _ := s.ctx.CacheContext()
					_, err := s.msgServer.ApproveRoleChange(cacheCtx, &types.MsgApproveRoleChange{Signer: buyer, ChangeId: id, Reason: tc.otherReason})
					s.Require().NoError(err)
					s.ctx.EventManager().EmitEvents(cacheCtx.EventManager().Events())
				})
				s.Require().True(s.approveWithReason(id, buyer, tc.otherReason))
			})
			s.Require().Len(updated, 1)
			s.Require().Equal("foreclosure:notice-42", updated[0].Reason)
			s.Require().Len(appliedEvents, 1)
			s.Require().Equal("foreclosure:notice-42", appliedEvents[0].Reason)
		})
	}
}

// TestMaintainerMustGiveOwnReason verifies that the maintainer's authority cannot be used with a reason
// from someone else, including when the maintainer also holds another role or was only just appointed.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) TestMaintainerMustGiveOwnReason() {
	s.Run("maintainer that is also the secured party", func() {
		controller, buyer := genAddr(), genAddr()
		key := s.registerWithRoles("dual-role", []types.RolesEntry{
			rolesEntry(roleController, controller), rolesEntry(roleSPForENote, s.maintainer),
		})
		// The policy needs the current controller, unless the maintainer uses its own authority.
		id, _ := s.proposeWithReason(key, s.maintainer, roleController, []string{buyer}, "")
		s.Require().False(s.approveWithReason(id, buyer, "buyer-reason"), "the buyer's reason must not stand in for the maintainer's")
		s.Require().Equal([]string{controller}, s.roleAddresses(key, roleController))

		_, err := s.msgServer.ApproveRoleChange(s.ctx, &types.MsgApproveRoleChange{Signer: s.maintainer, ChangeId: id, Reason: "  "})
		s.Require().ErrorContains(err, "reason is required")

		events := typedEvents[*types.EventRoleUpdated](s, func() {
			s.Require().True(s.approveWithReason(id, s.maintainer, "foreclosure:notice-7"))
		})
		s.Require().Len(events, 1)
		s.Require().Equal("foreclosure:notice-7", events[0].Reason)
	})

	s.Run("change completed by the ordinary path keeps the first reason", func() {
		controller, buyer := genAddr(), genAddr()
		key := s.registerWithRoles("ordinary-path", []types.RolesEntry{rolesEntry(roleController, controller)})
		id, _ := s.proposeWithReason(key, controller, roleController, []string{buyer}, "sale:deal-1")
		events := typedEvents[*types.EventRoleUpdated](s, func() {
			s.Require().True(s.approveWithReason(id, buyer, "other"))
		})
		s.Require().Len(events, 1)
		s.Require().Equal("sale:deal-1", events[0].Reason)
	})

	s.Run("previous maintainer's reason does not count for the new one", func() {
		controller, buyer, newMaintainer := genAddr(), genAddr(), genAddr()
		key := s.registerWithRoles("rotated", []types.RolesEntry{
			rolesEntry(roleController, controller), rolesEntry(roleSPForENote, newMaintainer),
		})
		id, _ := s.proposeWithReason(key, s.maintainer, roleController, []string{buyer}, "foreclosure:old-maintainer")
		s.Require().False(s.approve(id, newMaintainer), "approving only as the secured party")
		s.Require().NoError(s.registryKeeper.UpdateRegistryClassMaintainer(s.ctx, s.maintainer, exampleClassID, newMaintainer))

		s.Require().False(s.approve(id, buyer), "the new maintainer has not given a reason")
		change, err := s.registryKeeper.GetPendingRoleChange(s.ctx, id)
		s.Require().NoError(err)
		s.Require().NoError(change.Validate(), "the stored change must be exportable")
		s.Require().True(s.approveWithReason(id, newMaintainer, "foreclosure:new-maintainer"))
	})
}

// TestAssociateRegistryClass_RejectsOmittedRoles verifies that an entry cannot join a class that omits a
// role it holds, since the class would deny every later change to that role.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) TestAssociateRegistryClass_RejectsOmittedRoles() {
	_, err := s.msgServer.CreateRegistryClass(s.ctx, &types.MsgCreateRegistryClass{
		Signer: s.maintainer, Maintainer: s.maintainer, RegistryClassId: "lien-only", AssetClassId: s.nftClass.Id,
		RoleAuthorizations: []types.RoleAuthorization{lienOwnerPolicy()},
	})
	s.Require().NoError(err)
	key := s.registerWithRoles("omitted-role", []types.RolesEntry{
		rolesEntry(roleLienOwner, s.nftOwner), rolesEntry(roleController, s.nftOwner),
	})
	entry, err := s.registryKeeper.GetRegistry(s.ctx, key)
	s.Require().NoError(err)
	entry.RegistryClassId = ""
	s.Require().NoError(s.registryKeeper.SetRegistry(s.ctx, *entry))

	associate := &types.MsgAssociateRegistryClass{Signer: s.nftOwner, Key: key, RegistryClassId: "lien-only"}
	_, err = s.msgServer.AssociateRegistryClass(s.ctx, associate)
	s.Require().ErrorContains(err, `role CONTROLLER is not authorized by registry class "lien-only"`)

	_, err = s.msgServer.SetRoles(s.ctx, &types.MsgSetRoles{Signer: s.nftOwner, Key: key, RoleUpdates: []types.RoleUpdate{{Role: roleController}}})
	s.Require().NoError(err, "the role can be cleared while the entry has no class")
	_, err = s.msgServer.AssociateRegistryClass(s.ctx, associate)
	s.Require().NoError(err)
}

// TestFullBatchFitsInTxGasLimit verifies that the largest allowed batch of each kind fits in a tx, using
// the complete example policy, metadata scopes, several roles per loan, and the longest reason and memo.
func (s *ParticipantRolePoliciesAcceptanceTestSuite) TestFullBatchFitsInTxGasLimit() {
	/*
	 * The handler's gas is not all of a tx's gas. This leaves room for signature checks and collecting
	 * the fee; the gas for the size of the tx is added separately, since it depends on the batch.
	 */
	const txOverhead = 150_000
	const txSizeCostPerByte = 10
	requireFits := func(name string, msg interface{ Size() int }, handler func(ctx sdk.Context) error) {
		ctx := s.ctx.WithGasMeter(storetypes.NewInfiniteGasMeter())
		s.Require().NoError(handler(ctx), name)
		total := ctx.GasMeter().GasConsumed() + uint64(msg.Size()*txSizeCostPerByte) + txOverhead
		s.T().Logf("%s: %d items, about %d gas", name, types.MaxBatchRoleChangeItems, total)
		s.Require().Less(total, antewrapper.TxGasLimit, name)
	}

	spec := metadatatypes.ScopeSpecMetadataAddress(uuid.New())
	_, err := s.msgServer.CreateRegistryClass(s.ctx, &types.MsgCreateRegistryClass{
		Signer: s.maintainer, Maintainer: s.maintainer, RegistryClassId: "gas-class", AssetClassId: spec.String(),
		RoleAuthorizations: participantRoleAuthorizations(),
	})
	s.Require().NoError(err)

	owner, warehouse, servicer := genAddr(), genAddr(), genAddr()
	pledge := make([]types.BatchRoleUpdateItem, types.MaxBatchRoleChangeItems)
	release := make([]types.BatchRoleUpdateItem, types.MaxBatchRoleChangeItems)
	for i := range pledge {
		scope := metadatatypes.ScopeMetadataAddress(uuid.New())
		s.Require().NoError(s.app.MetadataKeeper.SetScope(s.ctx, *metadatatypes.NewScope(scope, spec,
			[]metadatatypes.Party{{Address: owner, Role: metadatatypes.PartyType_PARTY_TYPE_OWNER}}, nil, owner, false)))
		key := &types.RegistryKey{AssetClassId: spec.String(), NftId: scope.String()}
		s.Require().NoError(s.registryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{
			rolesEntry(roleController, owner), rolesEntry(roleLienOwner, owner), rolesEntry(roleServicer, servicer),
			rolesEntry(types.RegistryRole_REGISTRY_ROLE_ORIGINATOR, owner),
		}, "gas-class"))
		pledge[i] = types.BatchRoleUpdateItem{Key: key, RoleUpdates: []types.RoleUpdate{
			{Role: roleController, Addresses: []string{warehouse}},
			{Role: roleLienOwner, Addresses: []string{warehouse}},
			{Role: roleSPForENote, Addresses: []string{warehouse}},
			{Role: roleSPForLien, Addresses: []string{warehouse}},
		}}
		release[i] = types.BatchRoleUpdateItem{Key: key, RoleUpdates: []types.RoleUpdate{{Role: roleSPForENote}, {Role: roleSPForLien}}}
	}
	reason, memo := strings.Repeat("r", types.MaxLenReason), strings.Repeat("m", types.MaxLenMemo)

	var changeIDs []string
	propose := &types.MsgBatchProposeRoleChange{Signer: owner, Items: pledge, Reason: reason, Memo: memo}
	s.Require().NoError(propose.ValidateBasic())
	requireFits("propose", propose, func(ctx sdk.Context) error {
		resp, err := s.msgServer.BatchProposeRoleChange(ctx, propose)
		if err == nil {
			for _, result := range resp.Results {
				changeIDs = append(changeIDs, result.ChangeId)
			}
		}
		return err
	})

	// An approval that leaves the change pending has to store it again, with a second reason.
	partial := &types.MsgBatchApproveRoleChange{Signer: s.maintainer, ChangeIds: changeIDs, Reason: reason, Memo: memo}
	requireFits("approve without applying", partial, func(ctx sdk.Context) error {
		resp, err := s.msgServer.BatchApproveRoleChange(ctx, partial)
		if err == nil {
			s.Require().False(resp.Results[0].Applied)
		}
		return err
	})

	final := &types.MsgBatchApproveRoleChange{Signer: warehouse, ChangeIds: changeIDs, Reason: reason, Memo: memo}
	requireFits("approve and apply", final, func(ctx sdk.Context) error {
		resp, err := s.msgServer.BatchApproveRoleChange(ctx, final)
		if err == nil {
			for _, result := range resp.Results {
				s.Require().True(result.Applied)
			}
		}
		return err
	})

	set := &types.MsgBatchSetRoles{Signer: warehouse, Items: release, Reason: reason, Memo: memo}
	requireFits("set", set, func(ctx sdk.Context) error {
		_, err := s.msgServer.BatchSetRoles(ctx, set)
		return err
	})
}
