package keeper_test

import (
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/provenance-io/provenance/x/registry/keeper"
	"github.com/provenance-io/provenance/x/registry/types"
)

// createMaintainerTestClass creates a registry class for the suite's NFT class, maintained by user1,
// and registers the suite NFT under it.
func (s *KeeperTestSuite) createMaintainerTestClass() (types.RegistryClass, *types.RegistryKey) {
	class := types.RegistryClass{
		RegistryClassId:    "maintained-class",
		AssetClassId:       s.validNFTClass.Id,
		Maintainer:         s.user1,
		RoleAuthorizations: types.ControllerRoleAuthorizations(),
	}
	s.Require().NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, class))

	key := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}
	s.Require().NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, nil, class.RegistryClassId))
	return class, key
}

func (s *KeeperTestSuite) requireMaintainer(registryClassID, exp string) {
	class, err := s.app.RegistryKeeper.GetRegistryClass(s.ctx, registryClassID)
	s.Require().NoError(err)
	s.Require().NotNil(class)
	s.Require().Equal(exp, class.Maintainer, "maintainer of %s", registryClassID)
}

func (s *KeeperTestSuite) TestUpdateRegistryClassMaintainer() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	class, key := s.createMaintainerTestClass()
	newMaintainer := s.user2

	update := func(signer, registryClassID string) error {
		return s.runTx(func(ctx sdk.Context) error {
			_, err := msgServer.UpdateRegistryClassMaintainer(ctx, &types.MsgUpdateRegistryClassMaintainer{
				Signer: signer, RegistryClassId: registryClassID, NewMaintainer: newMaintainer, Reason: "key-rotation",
			})
			return err
		})
	}

	err := update(genAddr(), class.RegistryClassId)
	require.ErrorIs(err, types.ErrUnauthorized, "a signer that is not the maintainer must be rejected")
	s.requireMaintainer(class.RegistryClassId, s.user1)

	err = update(s.user1, "no-such-class")
	require.ErrorIs(err, types.ErrRegistryClassNotFound)

	s.ctx = s.ctx.WithEventManager(sdk.NewEventManager())
	require.NoError(update(s.user1, class.RegistryClassId))
	s.requireMaintainer(class.RegistryClassId, newMaintainer)

	expEvent, err := sdk.TypedEventToEvent(types.NewEventRegistryClassMaintainerUpdated(class.RegistryClassId, s.user1, newMaintainer, "key-rotation", ""))
	require.NoError(err)
	require.Equal(sdk.Events{expEvent}, s.ctx.EventManager().Events())

	// Only the new maintainer can now manage the class.
	err = s.app.RegistryKeeper.UpdateRegistryClassRoleAuthorization(s.ctx, s.user1, class.RegistryClassId, nil)
	require.ErrorIs(err, types.ErrUnauthorized, "the previous maintainer must not be able to update the policy")
	require.NoError(s.app.RegistryKeeper.UpdateRegistryClassRoleAuthorization(s.ctx, newMaintainer, class.RegistryClassId, nil))

	err = s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.UnregisterNFT(ctx, &types.MsgUnregisterNFT{Signer: s.user1, Key: key, Reason: "cleanup"})
		return err
	})
	require.ErrorIs(err, types.ErrUnauthorized, "the previous maintainer must not be able to unregister entries")
	require.NoError(s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.UnregisterNFT(ctx, &types.MsgUnregisterNFT{Signer: newMaintainer, Key: key, Reason: "cleanup"})
		return err
	}))
}

func (s *KeeperTestSuite) TestGovUpdateRegistryClassMaintainer() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	class, _ := s.createMaintainerTestClass()
	authority := s.app.RegistryKeeper.GetAuthority()

	update := func(authority, newMaintainer string) error {
		return s.runTx(func(ctx sdk.Context) error {
			_, err := msgServer.GovUpdateRegistryClassMaintainer(ctx, &types.MsgGovUpdateRegistryClassMaintainer{
				Authority: authority, RegistryClassId: class.RegistryClassId, NewMaintainer: newMaintainer,
			})
			return err
		})
	}

	err := update(s.user1, s.user2)
	require.ErrorContains(err, "expected "+`"`+authority+`"`, "even the maintainer cannot use the governance message")
	s.requireMaintainer(class.RegistryClassId, s.user1)

	err = update(authority, s.user1)
	require.ErrorContains(err, "is already the maintainer")

	require.NoError(update(authority, s.user2), "governance can transfer the class without the maintainer's signature")
	s.requireMaintainer(class.RegistryClassId, s.user2)
}
