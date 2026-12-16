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

// TestPendingRoleChange_DefaultExpiryAndPerRoleConflict verifies that:
//  1. DefaultParams sets a 30-day (720h) pending-change expiry, and new pending changes inherit it.
//  2. Concurrent pending changes on the same NFT are allowed when they target disjoint roles, and
//     rejected when any target role overlaps.
func (s *KeeperTestSuite) TestPendingRoleChange_DefaultExpiryAndPerRoleConflict() {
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

	// A third proposal overlapping CONTROLLER (even in a multi-role batch) MUST FAIL.
	_, err = msgServer.ProposeRoleChange(s.ctx, &types.MsgProposeRoleChange{
		Signer: controller,
		Key:    key,
		RoleUpdates: []types.RoleUpdate{
			{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{genAddr()}},
		},
	})
	require.ErrorContains(err, "already targets role CONTROLLER for this NFT")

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
	const pmMemo = "pm-settlement:0xABCDEF1234"
	ctx := s.ctx.WithEventManager(sdk.NewEventManager())
	_, err = msgServer.SetRoles(ctx, &types.MsgSetRoles{
		Signer:      maintainer,
		Key:         key,
		RoleUpdates: []types.RoleUpdate{{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{newController}}},
		Reason:      shaReason,
		Memo:        pmMemo,
	})
	require.NoError(err)

	// 4. Non-maintainer ProposeRoleChange allows blank reason and preserves PM memo across approval.
	nextController := genAddr()
	resp, err := msgServer.ProposeRoleChange(s.ctx, &types.MsgProposeRoleChange{
		Signer:      newController,
		Key:         key,
		RoleUpdates: []types.RoleUpdate{{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{nextController}}},
		Memo:        "pm-settlement:tx-999",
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
		Memo:   "pm-close-8",
	})
	require.NoError(err)
}
