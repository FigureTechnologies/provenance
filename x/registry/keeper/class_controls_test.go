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
