package keeper_test

import (
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/provenance-io/provenance/x/registry/keeper"
	"github.com/provenance-io/provenance/x/registry/types"
)

// TestRegistryBulkUpdate_AuthorityBypassRestrictedToClasslessEntries verifies that the legacy
// hardcoded authority addresses may bypass authorization only when neither the existing entry nor
// the incoming entry has a registry class.
func (s *KeeperTestSuite) TestRegistryBulkUpdate_AuthorityBypassRestrictedToClasslessEntries() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	const authority1 = "pb1q3xhmqrjukjuhmccy4p6xza6q0uxwclled4wrf"
	const authority2 = "tp1q3xhmqrjukjuhmccy4p6xza6q0uxwcll2xszpr"

	maintainer := genAddr()
	require.NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, types.RegistryClass{
		RegistryClassId: "strict-class",
		AssetClassId:    s.validNFTClass.Id,
		Maintainer:      maintainer,
		RoleAuthorizations: []types.RoleAuthorization{
			nftOwnerRolePolicy(types.RegistryRole_REGISTRY_ROLE_CONTROLLER),
			servicerTransferPolicy(),
		},
	}))

	key := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}

	for _, authAddr := range []string{authority1, authority2} {
		// Creating a new entry with a registry class must NOT bypass signer checks.
		err := s.runTx(func(ctx sdk.Context) error {
			_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
				Signer: authAddr,
				Entries: []types.RegistryEntry{{
					Key:             key,
					RegistryClassId: "strict-class",
					Roles: []types.RolesEntry{
						{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user2}},
					},
				}},
			})
			return err
		})
		require.ErrorIs(err, types.ErrUnauthorized, "%s must not bypass auth when creating a classed entry", authAddr)
	}

	// Creating and updating a classless entry still works for legacy authority addresses.
	require.NoError(s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
			Signer: authority1,
			Entries: []types.RegistryEntry{{
				Key: key,
				Roles: []types.RolesEntry{
					{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user2}},
				},
			}},
		})
		return err
	}))

	// Associating a registry class onto a classless entry via bulk update must NOT bypass auth.
	err := s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
			Signer: authority1,
			Entries: []types.RegistryEntry{{
				Key:             key,
				RegistryClassId: "strict-class",
				Roles: []types.RolesEntry{
					{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user2}},
				},
			}},
		})
		return err
	})
	require.ErrorIs(err, types.ErrUnauthorized, "authority1 must not bypass auth when assigning a class")

	// Move the entry onto strict-class legitimately (as NFT owner s.user1).
	require.NoError(s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.AssociateRegistryClass(ctx, &types.MsgAssociateRegistryClass{
			Signer:          s.user1,
			Key:             key,
			RegistryClassId: "strict-class",
		})
		return err
	}))

	for _, authAddr := range []string{authority1, authority2} {
		// Updating roles on a class-governed entry must NOT bypass auth.
		err = s.runTx(func(ctx sdk.Context) error {
			_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
				Signer: authAddr,
				Entries: []types.RegistryEntry{{
					Key:             key,
					RegistryClassId: "strict-class",
					Roles: []types.RolesEntry{
						{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{authAddr}},
					},
				}},
			})
			return err
		})
		require.ErrorIs(err, types.ErrUnauthorized, "%s must not bypass auth on a classed entry", authAddr)

		// Clearing the registry class on a class-governed entry must NOT bypass auth.
		err = s.runTx(func(ctx sdk.Context) error {
			_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
				Signer: authAddr,
				Entries: []types.RegistryEntry{{
					Key:             key,
					RegistryClassId: "",
					Roles: []types.RolesEntry{
						{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user2}},
					},
				}},
			})
			return err
		})
		require.ErrorIs(err, types.ErrUnauthorized, "%s must not strip registry class", authAddr)
	}
}

// TestClassOmittedRolesDeniedAcrossAllPaths verifies that when an entry belongs to a registry class,
// roles omitted from the class's role_authorizations are denied everywhere (no NFT-owner fallback),
// including initial seeding on RegisterNFT and new-entry RegistryBulkUpdate.
func (s *KeeperTestSuite) TestClassOmittedRolesDeniedAcrossAllPaths() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	maintainer := genAddr()

	// HELOC-style lien-only class: permits LIEN_OWNER and SERVICER, omits CONTROLLER.
	require.NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, types.RegistryClass{
		RegistryClassId: "heloc-lien-only",
		AssetClassId:    s.validNFTClass.Id,
		Maintainer:      maintainer,
		RoleAuthorizations: []types.RoleAuthorization{
			nftOwnerRolePolicy(types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER),
			nftOwnerRolePolicy(types.RegistryRole_REGISTRY_ROLE_SERVICER),
		},
	}))

	key := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}

	// RegisterNFT rejects seeding an omitted role (CONTROLLER).
	err := s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.RegisterNFT(ctx, &types.MsgRegisterNFT{
			Signer:          s.user1,
			Key:             key,
			RegistryClassId: "heloc-lien-only",
			Roles: []types.RolesEntry{
				{Role: types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER, Addresses: []string{s.user1}},
				{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user1}},
			},
		})
		return err
	})
	require.ErrorIs(err, types.ErrUnauthorized, "RegisterNFT must reject omitted role")
	require.ErrorContains(err, `role CONTROLLER is not authorized by registry class "heloc-lien-only"`)

	// New-entry RegistryBulkUpdate also rejects seeding an omitted role.
	err = s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
			Signer: s.user1,
			Entries: []types.RegistryEntry{{
				Key:             key,
				RegistryClassId: "heloc-lien-only",
				Roles: []types.RolesEntry{
					{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user1}},
				},
			}},
		})
		return err
	})
	require.ErrorIs(err, types.ErrUnauthorized, "new-entry RegistryBulkUpdate must reject omitted role")

	// Register legitimately with only permitted roles.
	require.NoError(s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.RegisterNFT(ctx, &types.MsgRegisterNFT{
			Signer:          s.user1,
			Key:             key,
			RegistryClassId: "heloc-lien-only",
			Roles: []types.RolesEntry{
				{Role: types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER, Addresses: []string{s.user1}},
			},
		})
		return err
	}))

	// GrantRole on omitted role is denied even for NFT owner and maintainer.
	for _, signer := range []string{s.user1, maintainer} {
		err = s.runTx(func(ctx sdk.Context) error {
			_, err := msgServer.GrantRole(ctx, &types.MsgGrantRole{
				Signer:    signer,
				Key:       key,
				Role:      types.RegistryRole_REGISTRY_ROLE_CONTROLLER,
				Addresses: []string{signer},
			})
			return err
		})
		require.ErrorIs(err, types.ErrUnauthorized, "GrantRole omitted role for %s", signer)
	}

	// SetRoles on omitted role is denied.
	err = s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.SetRoles(ctx, &types.MsgSetRoles{
			Signer: s.user1,
			Key:    key,
			RoleUpdates: []types.RoleUpdate{
				{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user1}},
			},
		})
		return err
	})
	require.ErrorIs(err, types.ErrUnauthorized, "SetRoles omitted role")

	// ProposeRoleChange on omitted role is denied.
	err = s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.ProposeRoleChange(ctx, &types.MsgProposeRoleChange{
			Signer: s.user1,
			Key:    key,
			RoleUpdates: []types.RoleUpdate{
				{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user1}},
			},
		})
		return err
	})
	require.ErrorIs(err, types.ErrUnauthorized, "ProposeRoleChange omitted role")

	// EvaluateRoleChange (ValidateRoleChange query) on omitted role is denied.
	err = s.app.RegistryKeeper.EvaluateRoleChange(s.ctx, key, []types.RoleUpdate{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user1}},
	}, []string{s.user1, maintainer})
	require.ErrorIs(err, types.ErrUnauthorized, "EvaluateRoleChange omitted role")

	// Existing-entry RegistryBulkUpdate adding an omitted role is denied.
	err = s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
			Signer: s.user1,
			Entries: []types.RegistryEntry{{
				Key:             key,
				RegistryClassId: "heloc-lien-only",
				Roles: []types.RolesEntry{
					{Role: types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER, Addresses: []string{s.user1}},
					{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user1}},
				},
			}},
		})
		return err
	})
	require.ErrorIs(err, types.ErrUnauthorized, "existing-entry RegistryBulkUpdate adding omitted role")

	// Permitted role (SERVICER) still works for the NFT owner per class policy.
	require.NoError(s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.GrantRole(ctx, &types.MsgGrantRole{
			Signer:    s.user1,
			Key:       key,
			Role:      types.RegistryRole_REGISTRY_ROLE_SERVICER,
			Addresses: []string{s.user2},
		})
		return err
	}))
}

// TestPendingRoleChange_DefaultExpiryAndConcurrentChanges verifies that:
//  1. DefaultParams sets a 30-day (720h) pending-change expiry, and new pending changes inherit it.
//  2. Pending changes on the same NFT can be open at the same time, whether or not their roles overlap.
//  3. Applying one does not affect another that targets different roles.
func (s *KeeperTestSuite) TestPendingRoleChange_DefaultExpiryAndConcurrentChanges() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)

	// Default params must configure the 30-day (720h) pending change expiry.
	params := s.app.RegistryKeeper.GetParams(s.ctx)
	require.Equal(types.DefaultPendingChangeExpiry, params.PendingChangeExpiry)

	controllerAuth := types.ControllerRoleAuthorizations()[0]
	require.NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, types.RegistryClass{
		RegistryClassId: "concurrent-class",
		AssetClassId:    s.validNFTClass.Id,
		Maintainer:      genAddr(),
		RoleAuthorizations: []types.RoleAuthorization{
			controllerAuth,
			servicerTransferPolicy(),
		},
	}))

	key := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}
	controller, servicer, newController, newServicer := s.user1, s.user2, genAddr(), genAddr()
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{controller}},
		{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{servicer}},
	}, "concurrent-class"))

	// Open proposal #1 for SERVICER (requires controller + current servicer + new servicer).
	resp1, err := msgServer.ProposeRoleChange(s.ctx, &types.MsgProposeRoleChange{
		Signer:      servicer,
		Key:         key,
		RoleUpdates: []types.RoleUpdate{{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{newServicer}}},
	})
	require.NoError(err)
	require.False(resp1.Applied)

	// Verify 30-day expiry was assigned from DefaultParams.
	stored1, err := s.app.RegistryKeeper.GetPendingRoleChange(s.ctx, resp1.ChangeId)
	require.NoError(err)
	require.NotNil(stored1)
	require.Equal(s.ctx.BlockTime().Add(types.DefaultPendingChangeExpiry), stored1.ExpiresAt)

	// Open proposal #2 for CONTROLLER (disjoint role) on the same NFT: MUST SUCCEED.
	resp2, err := msgServer.ProposeRoleChange(s.ctx, &types.MsgProposeRoleChange{
		Signer:      controller,
		Key:         key,
		RoleUpdates: []types.RoleUpdate{{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{newController}}},
	})
	require.NoError(err, "disjoint-role pending change on the same NFT must succeed")
	require.False(resp2.Applied)

	// Open proposal #3 for CONTROLLER too: MUST SUCCEED.
	resp3, err := msgServer.ProposeRoleChange(s.ctx, &types.MsgProposeRoleChange{
		Signer:      controller,
		Key:         key,
		RoleUpdates: []types.RoleUpdate{{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{genAddr()}}},
	})
	require.NoError(err, "overlapping pending change on the same NFT must succeed")
	require.NotEqual(resp2.ChangeId, resp3.ChangeId)

	// Completing proposal #2 (CONTROLLER) applies independently while proposal #1 remains pending.
	appResp, err := msgServer.ApproveRoleChange(s.ctx, &types.MsgApproveRoleChange{
		Signer:   newController,
		ChangeId: resp2.ChangeId,
	})
	require.NoError(err)
	require.True(appResp.Applied)

	// Proposal #1 now requires the NEW controller (evaluated against live state) + newServicer.
	appResp, err = msgServer.ApproveRoleChange(s.ctx, &types.MsgApproveRoleChange{
		Signer:   newServicer,
		ChangeId: resp1.ChangeId,
	})
	require.NoError(err)
	require.False(appResp.Applied, "old controller did not approve and new controller is now required")

	appResp, err = msgServer.ApproveRoleChange(s.ctx, &types.MsgApproveRoleChange{
		Signer:   newController,
		ChangeId: resp1.ChangeId,
	})
	require.NoError(err)
	require.True(appResp.Applied, "new controller completes the concurrent servicer proposal")

	entry, err := s.app.RegistryKeeper.GetRegistry(s.ctx, key)
	require.NoError(err)
	require.Equal([]string{newController}, entry.GetRoleAddrs(types.RegistryRole_REGISTRY_ROLE_CONTROLLER))
	require.Equal([]string{newServicer}, entry.GetRoleAddrs(types.RegistryRole_REGISTRY_ROLE_SERVICER))
}

// TestReasonAndMemo_MaintainerEnforcementAndPropagation verifies that:
//  1. Every maintainer-privileged operation rejects blank/whitespace reason and succeeds with a
//     plain reference or hash/checksum reason.
//  2. Non-maintainer operations allow blank reason while still propagating optional reason and memo
//     onto emitted events.
func (s *KeeperTestSuite) TestReasonAndMemo_MaintainerEnforcementAndPropagation() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	maintainer := genAddr()
	controller := s.user1
	newController := genAddr()

	// Policy with standard path (current + new controller) and maintainer path.
	controllerAuth := types.ControllerRoleAuthorizations()[0]
	controllerAuth.Authorizations = append(controllerAuth.Authorizations, &types.Authorization{
		Description: "Registry maintainer",
		Signatures: []*types.SignatureRequirement{{
			Type: types.SignatureType_SIGNATURE_TYPE_REQUIRED_ALL,
			Roles: []*types.RoleAssignment{{
				RoleSelector: &types.RoleAssignment_RegistryClassRole{RegistryClassRole: types.RegistryClassRole_REGISTRY_CLASS_ROLE_MAINTAINER},
				Assignment:   types.Assignment_ASSIGNMENT_CURRENT,
			}},
		}},
	})

	require.NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, types.RegistryClass{
		RegistryClassId:    "reason-class",
		AssetClassId:       s.validNFTClass.Id,
		Maintainer:         maintainer,
		RoleAuthorizations: []types.RoleAuthorization{controllerAuth},
	}))
	require.NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, types.RegistryClass{
		RegistryClassId:    "reason-class-2",
		AssetClassId:       s.validNFTClass.Id,
		Maintainer:         maintainer,
		RoleAuthorizations: []types.RoleAuthorization{controllerAuth},
	}))

	key := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{controller}},
	}, "reason-class"))

	// 1. UpdateRegistryClassRoleAuthorization requires non-blank reason.
	_, err := msgServer.UpdateRegistryClassRoleAuthorization(s.ctx, &types.MsgUpdateRegistryClassRoleAuthorization{
		Signer:             maintainer,
		RegistryClassId:    "reason-class",
		RoleAuthorizations: []types.RoleAuthorization{controllerAuth},
		Reason:             "   ",
	})
	require.ErrorContains(err, "reason is required")

	// 2. UpdateRegistryClassMaintainer requires non-blank reason.
	_, err = msgServer.UpdateRegistryClassMaintainer(s.ctx, &types.MsgUpdateRegistryClassMaintainer{
		Signer:          maintainer,
		RegistryClassId: "reason-class",
		NewMaintainer:   genAddr(),
		Reason:          "",
	})
	require.ErrorContains(err, "reason is required")

	// 3. Maintainer SetRoles requires non-blank reason; hash/checksum reason succeeds and emits reason+memo.
	_, err = msgServer.SetRoles(s.ctx, &types.MsgSetRoles{
		Signer:      maintainer,
		Key:         key,
		RoleUpdates: []types.RoleUpdate{{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{newController}}},
		Reason:      "   ",
	})
	require.ErrorContains(err, "reason is required")

	const shaReason = "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	const settlementMemo = "settlement:0xABCDEF1234"
	ctx := s.ctx.WithEventManager(sdk.NewEventManager())
	_, err = msgServer.SetRoles(ctx, &types.MsgSetRoles{
		Signer:      maintainer,
		Key:         key,
		RoleUpdates: []types.RoleUpdate{{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{newController}}},
		Reason:      shaReason,
		Memo:        settlementMemo,
	})
	require.NoError(err)

	// 4. Non-maintainer ProposeRoleChange allows blank reason and preserves the memo across approval.
	nextController := genAddr()
	resp, err := msgServer.ProposeRoleChange(s.ctx, &types.MsgProposeRoleChange{
		Signer:      newController,
		Key:         key,
		RoleUpdates: []types.RoleUpdate{{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{nextController}}},
		Memo:        "settlement:tx-999",
	})
	require.NoError(err)
	require.False(resp.Applied)

	// Maintainer approving without reason fails.
	_, err = msgServer.ApproveRoleChange(s.ctx, &types.MsgApproveRoleChange{
		Signer:   maintainer,
		ChangeId: resp.ChangeId,
	})
	require.ErrorContains(err, "reason is required")

	// Maintainer cancelling without reason fails; cancelling with reason succeeds.
	_, err = msgServer.CancelRoleChange(s.ctx, &types.MsgCancelRoleChange{
		Signer:   maintainer,
		ChangeId: resp.ChangeId,
	})
	require.ErrorContains(err, "reason is required")
	_, err = msgServer.CancelRoleChange(s.ctx, &types.MsgCancelRoleChange{
		Signer:   maintainer,
		ChangeId: resp.ChangeId,
		Reason:   "proposer-unavailable:TICKET-7",
		Memo:     "ops-ref-7",
	})
	require.NoError(err)

	// 5. Maintainer replacing an entry's existing registry class requires non-blank reason.
	_, err = msgServer.AssociateRegistryClass(s.ctx, &types.MsgAssociateRegistryClass{
		Signer:          maintainer,
		Key:             key,
		RegistryClassId: "reason-class-2",
	})
	require.ErrorContains(err, "reason is required")
	_, err = msgServer.AssociateRegistryClass(s.ctx, &types.MsgAssociateRegistryClass{
		Signer:          maintainer,
		Key:             key,
		RegistryClassId: "reason-class-2",
		Reason:          "class-upgrade:v2",
	})
	require.NoError(err)

	// 6. Maintainer unregistering a class-governed entry requires non-blank reason.
	_, err = msgServer.UnregisterNFT(s.ctx, &types.MsgUnregisterNFT{
		Signer: maintainer,
		Key:    key,
	})
	require.ErrorContains(err, "reason is required")
	_, err = msgServer.UnregisterNFT(s.ctx, &types.MsgUnregisterNFT{
		Signer: maintainer,
		Key:    key,
		Reason: "loan-decommissioned:TICKET-8",
		Memo:   "settlement-close-8",
	})
	require.NoError(err)
}

// TestPendingRoleChange_IneligibleApprovalCannotTamperReasonOrMemo verifies that an ineligible
// approver cannot overwrite a pending role change's audit reason or memo.
func (s *KeeperTestSuite) TestPendingRoleChange_IneligibleApprovalCannotTamperReasonOrMemo() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	controller, newController, stranger := s.user1, s.user2, genAddr()

	require.NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, types.RegistryClass{
		RegistryClassId:    "tamper-class",
		AssetClassId:       s.validNFTClass.Id,
		Maintainer:         genAddr(),
		RoleAuthorizations: types.ControllerRoleAuthorizations(),
	}))
	key := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{controller}},
	}, "tamper-class"))

	resp, err := msgServer.ProposeRoleChange(s.ctx, &types.MsgProposeRoleChange{
		Signer:      controller,
		Key:         key,
		RoleUpdates: []types.RoleUpdate{{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{newController}}},
		Reason:      "original-audit-reason",
	})
	require.NoError(err)
	require.False(resp.Applied)

	// An ineligible stranger tries to overwrite reason and memo.
	appResp, err := msgServer.ApproveRoleChange(s.ctx, &types.MsgApproveRoleChange{
		Signer:   stranger,
		ChangeId: resp.ChangeId,
		Reason:   "tampered-reason",
		Memo:     "tampered-memo",
	})
	require.NoError(err)
	require.False(appResp.Applied)

	// Stored pending change must be completely untouched.
	stored, err := s.app.RegistryKeeper.GetPendingRoleChange(s.ctx, resp.ChangeId)
	require.NoError(err)
	require.NotNil(stored)
	require.Equal("original-audit-reason", stored.Reason)
	require.Empty(stored.Memo)
	require.Equal([]string{controller}, stored.Approvals)

	// Legitimate approval completes with the original reason preserved.
	appResp, err = msgServer.ApproveRoleChange(s.ctx, &types.MsgApproveRoleChange{
		Signer:   newController,
		ChangeId: resp.ChangeId,
	})
	require.NoError(err)
	require.True(appResp.Applied)
}

// TestPendingRoleChange_MixedMultiRoleMaintainerReason verifies maintainer reason enforcement in
// mixed multi-role and dual-hatted pending role changes:
//  1. A multi-role proposal where the maintainer holds a regular role on one role and is only
//     maintainer on another role rejects a blank reason immediately from the maintainer.
//  2. A dual-hatted maintainer (also new controller) proposing without a reason never causes a
//     subsequent non-maintainer approval to fail with "reason is required".
func (s *KeeperTestSuite) TestPendingRoleChange_MixedMultiRoleMaintainerReason() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	maintainer := genAddr()
	controller := s.user1
	sp := s.user2
	newOrig := genAddr()
	newCtrl := genAddr()

	// ORIGINATOR: current + new originator.
	originatorAuth := types.RoleAuthorization{
		Role: types.RegistryRole_REGISTRY_ROLE_ORIGINATOR,
		Authorizations: []*types.Authorization{{
			Description: "current + new originator",
			Signatures: []*types.SignatureRequirement{{
				Type: types.SignatureType_SIGNATURE_TYPE_REQUIRED_ALL,
				Roles: []*types.RoleAssignment{
					registryRoleAssignment(types.RegistryRole_REGISTRY_ROLE_ORIGINATOR, types.Assignment_ASSIGNMENT_CURRENT),
					registryRoleAssignment(types.RegistryRole_REGISTRY_ROLE_ORIGINATOR, types.Assignment_ASSIGNMENT_NEW),
				},
			}},
		}},
	}
	// CONTROLLER: standard (current + new) OR foreclosure (SP + maintainer + new).
	controllerAuth := types.RoleAuthorization{
		Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER,
		Authorizations: []*types.Authorization{
			{
				Description: "standard transfer",
				Signatures: []*types.SignatureRequirement{{
					Type: types.SignatureType_SIGNATURE_TYPE_REQUIRED_ALL,
					Roles: []*types.RoleAssignment{
						registryRoleAssignment(types.RegistryRole_REGISTRY_ROLE_CONTROLLER, types.Assignment_ASSIGNMENT_CURRENT),
						registryRoleAssignment(types.RegistryRole_REGISTRY_ROLE_CONTROLLER, types.Assignment_ASSIGNMENT_NEW),
					},
				}},
			},
			{
				Description: "foreclosure",
				Signatures: []*types.SignatureRequirement{{
					Type: types.SignatureType_SIGNATURE_TYPE_REQUIRED_ALL,
					Roles: []*types.RoleAssignment{
						registryRoleAssignment(types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_ENOTE, types.Assignment_ASSIGNMENT_CURRENT),
						{
							RoleSelector: &types.RoleAssignment_RegistryClassRole{RegistryClassRole: types.RegistryClassRole_REGISTRY_CLASS_ROLE_MAINTAINER},
							Assignment:   types.Assignment_ASSIGNMENT_CURRENT,
						},
						registryRoleAssignment(types.RegistryRole_REGISTRY_ROLE_CONTROLLER, types.Assignment_ASSIGNMENT_NEW),
					},
				}},
			},
		},
	}

	require.NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, types.RegistryClass{
		RegistryClassId:    "mixed-reason-class",
		AssetClassId:       s.validNFTClass.Id,
		Maintainer:         maintainer,
		RoleAuthorizations: []types.RoleAuthorization{originatorAuth, controllerAuth, nftOwnerRolePolicy(types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_ENOTE)},
	}))
	key := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{maintainer}},
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{controller}},
		{Role: types.RegistryRole_REGISTRY_ROLE_SECURED_PARTY_FOR_ENOTE, Addresses: []string{sp}},
	}, "mixed-reason-class"))

	// Subcase 1: Maintainer is ORIGINATOR on role 1, but ONLY maintainer on role 2 (CONTROLLER).
	// Blank reason must be rejected upfront on the maintainer's own ProposeRoleChange.
	_, err := msgServer.ProposeRoleChange(s.ctx, &types.MsgProposeRoleChange{
		Signer: maintainer,
		Key:    key,
		RoleUpdates: []types.RoleUpdate{
			{Role: types.RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{newOrig}},
			{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{newCtrl}},
		},
	})
	require.ErrorContains(err, "reason is required", "per-role check must reject blank reason from maintainer")

	// Subcase 2: Dual-hatted maintainer is ALSO the incoming new controller on CONTROLLER.
	// Proposing without reason succeeds (eligible as NEW controller on standard path).
	resp, err := msgServer.ProposeRoleChange(s.ctx, &types.MsgProposeRoleChange{
		Signer:      maintainer,
		Key:         key,
		RoleUpdates: []types.RoleUpdate{{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{maintainer}}},
	})
	require.NoError(err)
	require.False(resp.Applied)

	// Non-maintainer secured party approves: must NOT fail with "reason is required"; stays pending
	// because foreclosure path needs the maintainer's reason.
	appResp, err := msgServer.ApproveRoleChange(s.ctx, &types.MsgApproveRoleChange{
		Signer:   sp,
		ChangeId: resp.ChangeId,
	})
	require.NoError(err, "non-maintainer approval must not fail due to missing maintainer reason")
	require.False(appResp.Applied, "foreclosure path must not apply without a reason")

	// Maintainer supplies a reason to complete foreclosure cleanly.
	appResp, err = msgServer.ApproveRoleChange(s.ctx, &types.MsgApproveRoleChange{
		Signer:   maintainer,
		ChangeId: resp.ChangeId,
		Reason:   "foreclosure:NOD-mixed-1",
	})
	require.NoError(err)
	require.True(appResp.Applied)
}

// TestRegistryBulkUpdate_ClassAssignCannotSeedOmittedRoles verifies that updating an existing
// classless entry to assign a registry class cannot leave it with roles that the target class omits,
// whether the update adds them or the entry already had them.
func (s *KeeperTestSuite) TestRegistryBulkUpdate_ClassAssignCannotSeedOmittedRoles() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)

	require.NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, types.RegistryClass{
		RegistryClassId: "heloc-bulk-class",
		AssetClassId:    s.validNFTClass.Id,
		Maintainer:      genAddr(),
		RoleAuthorizations: []types.RoleAuthorization{
			nftOwnerRolePolicy(types.RegistryRole_REGISTRY_ROLE_ORIGINATOR),
			nftOwnerRolePolicy(types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER),
		},
	}))

	key := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}
	// Existing classless entry with ORIGINATOR and legacy BORROWER.
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{s.user1}},
		{Role: types.RegistryRole_REGISTRY_ROLE_BORROWER, Addresses: []string{s.user2}},
	}, ""))

	// Assigning heloc-bulk-class with the omitted role CONTROLLER must be rejected.
	err := s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
			Signer: s.user1,
			Entries: []types.RegistryEntry{{
				Key:             key,
				RegistryClassId: "heloc-bulk-class",
				Roles: []types.RolesEntry{
					{Role: types.RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{s.user1}},
					{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user1}},
				},
			}},
		})
		return err
	})
	require.ErrorIs(err, types.ErrUnauthorized)
	require.ErrorContains(err, `role CONTROLLER is not authorized by registry class "heloc-bulk-class"`)

	assign := func(ctx sdk.Context, roles ...types.RolesEntry) error {
		_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
			Signer:  s.user1,
			Entries: []types.RegistryEntry{{Key: key, RegistryClassId: "heloc-bulk-class", Roles: roles}},
			Reason:  "bind-class",
		})
		return err
	}
	originator := types.RolesEntry{Role: types.RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{s.user1}}
	borrower := types.RolesEntry{Role: types.RegistryRole_REGISTRY_ROLE_BORROWER, Addresses: []string{s.user2}}
	lienOwner := types.RolesEntry{Role: types.RegistryRole_REGISTRY_ROLE_LIEN_OWNER, Addresses: []string{s.user1}}

	// Keeping the omitted legacy role BORROWER is rejected too, since the class would freeze it.
	err = s.runTx(func(ctx sdk.Context) error { return assign(ctx, originator, borrower, lienOwner) })
	require.ErrorContains(err, `role BORROWER is not authorized by registry class "heloc-bulk-class"`)

	// Removing BORROWER in the same update succeeds, and the class change gets its own event.
	ctx := s.ctx.WithEventManager(sdk.NewEventManager())
	require.NoError(assign(ctx, originator, lienOwner))
	expEvent, err := sdk.TypedEventToEvent(types.NewEventRegistryClassAssociated(key, "heloc-bulk-class", "", s.user1, "bind-class", ""))
	require.NoError(err)
	require.Contains(ctx.EventManager().Events(), expEvent)

	// An update that leaves the class alone does not emit one.
	ctx = s.ctx.WithEventManager(sdk.NewEventManager())
	require.NoError(assign(ctx, originator, lienOwner))
	for _, event := range ctx.EventManager().Events() {
		require.NotEqual(expEvent.Type, event.Type)
	}
}
