package keeper_test

import (
	"github.com/google/uuid"

	sdk "github.com/cosmos/cosmos-sdk/types"

	metadatatypes "github.com/provenance-io/provenance/x/metadata/types"
	"github.com/provenance-io/provenance/x/registry/keeper"
	"github.com/provenance-io/provenance/x/registry/types"
)

// newScopeOwnedBy stores a new scope with a new specification id, with owner as its data owner and
// value owner, and returns the scope id and the specification id.
func (s *KeeperTestSuite) newScopeOwnedBy(owner string) (string, string) {
	scopeID := metadatatypes.ScopeMetadataAddress(uuid.New())
	specID := metadatatypes.ScopeSpecMetadataAddress(uuid.New())
	scope := metadatatypes.NewScope(scopeID, specID,
		[]metadatatypes.Party{{Address: owner, Role: metadatatypes.PartyType_PARTY_TYPE_OWNER}}, nil, owner, false)
	s.Require().NoError(s.app.MetadataKeeper.SetScope(s.ctx, *scope))
	return scopeID.String(), specID.String()
}

func (s *KeeperTestSuite) TestScopeMustBeRegisteredUnderItsSpecification() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	scopeID, specID := s.newScopeOwnedBy(s.user1)
	otherSpecID := metadatatypes.ScopeSpecMetadataAddress(uuid.New()).String()
	roles := []types.RolesEntry{{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user1}}}

	register := func(assetClassID string) error {
		return s.runTx(func(ctx sdk.Context) error {
			_, err := msgServer.RegisterNFT(ctx, &types.MsgRegisterNFT{
				Signer: s.user1, Key: &types.RegistryKey{AssetClassId: assetClassID, NftId: scopeID}, Roles: roles,
			})
			return err
		})
	}
	bulkRegister := func(assetClassID string) error {
		return s.runTx(func(ctx sdk.Context) error {
			_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
				Signer: s.user1,
				Entries: []types.RegistryEntry{{
					Key: &types.RegistryKey{AssetClassId: assetClassID, NftId: scopeID}, Roles: roles,
				}},
			})
			return err
		})
	}

	for _, assetClassID := range []string{otherSpecID, s.validNFTClass.Id, "anything-goes"} {
		require.ErrorIs(register(assetClassID), types.ErrScopeAssetClassMismatch, "RegisterNFT under %q", assetClassID)
		require.ErrorIs(bulkRegister(assetClassID), types.ErrScopeAssetClassMismatch, "RegistryBulkUpdate under %q", assetClassID)
	}

	require.NoError(register(specID), "the scope can be registered under its own specification")
	require.NoError(bulkRegister(specID), "the entry can be updated with a bulk update")

	entries, _, err := s.app.RegistryKeeper.GetRegistries(s.ctx, nil, "")
	require.NoError(err)
	require.Len(entries, 1, "only the entry under the scope's specification must exist")
	require.Equal(specID, entries[0].Key.AssetClassId)
}

// TestExistingMismatchedScopeEntry verifies that an entry stored before the specification check
// still accepts updates, but cannot be given a registry class.
func (s *KeeperTestSuite) TestExistingMismatchedScopeEntry() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	scopeID, _ := s.newScopeOwnedBy(s.user1)
	otherSpecID := metadatatypes.ScopeSpecMetadataAddress(uuid.New()).String()
	key := &types.RegistryKey{AssetClassId: otherSpecID, NftId: scopeID}
	require.NoError(s.app.RegistryKeeper.SetRegistry(s.ctx, types.RegistryEntry{Key: key}))

	require.NoError(s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
			Signer: s.user1,
			Entries: []types.RegistryEntry{{
				Key:   key,
				Roles: []types.RolesEntry{{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{s.user2}}},
			}},
		})
		return err
	}), "an existing entry must remain updatable")

	require.NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, types.RegistryClass{
		RegistryClassId: "other-spec-class", AssetClassId: otherSpecID, Maintainer: s.user2,
	}))
	err := s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.AssociateRegistryClass(ctx, &types.MsgAssociateRegistryClass{
			Signer: s.user1, Key: key, RegistryClassId: "other-spec-class",
		})
		return err
	})
	require.ErrorIs(err, types.ErrScopeAssetClassMismatch)
}
