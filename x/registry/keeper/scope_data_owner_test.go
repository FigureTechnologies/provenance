package keeper_test

import (
	"slices"

	"github.com/google/uuid"

	sdk "github.com/cosmos/cosmos-sdk/types"

	metadatatypes "github.com/provenance-io/provenance/x/metadata/types"
	"github.com/provenance-io/provenance/x/registry/keeper"
	"github.com/provenance-io/provenance/x/registry/types"
)

const scopeSignerErr = "signer is neither the value owner nor a required data owner of the scope"

// scopeSigners holds the addresses involved with a scope created by newScopeWithSigners.
type scopeSigners struct {
	scopeID, specID string

	valueOwner    string // the scope's value owner, not a data owner
	ownerParty    string // a required data owner with PARTY_TYPE_OWNER
	otherParty    string // a required data owner with PARTY_TYPE_ORIGINATOR
	optionalParty string // an optional data owner
	stranger      string // has no relationship to the scope
}

// key returns the registry key for the scope, using its specification id as the asset class id.
func (ss scopeSigners) key() *types.RegistryKey {
	return &types.RegistryKey{AssetClassId: ss.specID, NftId: ss.scopeID}
}

// newScopeWithSigners creates a scope whose value owner is not one of its data owners, with a
// required PARTY_TYPE_OWNER data owner, a required PARTY_TYPE_ORIGINATOR data owner, and an optional
// data owner.
func (s *KeeperTestSuite) newScopeWithSigners() scopeSigners {
	rv := scopeSigners{
		valueOwner:    genAddr(),
		ownerParty:    genAddr(),
		otherParty:    genAddr(),
		optionalParty: genAddr(),
		stranger:      genAddr(),
	}
	scopeID := metadatatypes.ScopeMetadataAddress(uuid.New())
	specID := metadatatypes.ScopeSpecMetadataAddress(uuid.New())
	scope := metadatatypes.NewScope(scopeID, specID, []metadatatypes.Party{
		{Address: rv.ownerParty, Role: metadatatypes.PartyType_PARTY_TYPE_OWNER},
		{Address: rv.otherParty, Role: metadatatypes.PartyType_PARTY_TYPE_ORIGINATOR},
		{Address: rv.optionalParty, Role: metadatatypes.PartyType_PARTY_TYPE_SERVICER, Optional: true},
	}, nil, rv.valueOwner, true)
	s.Require().NoError(s.app.MetadataKeeper.SetScope(s.ctx, *scope))
	rv.scopeID, rv.specID = scopeID.String(), specID.String()
	return rv
}

// scopeSignerCase is a signer of a scope created by newScopeWithSigners, and the error expected
// when it registers the scope or associates a registry class with the scope's entry.
type scopeSignerCase struct {
	name   string
	signer func(ss scopeSigners) string
	expErr string
}

var scopeSignerCases = []scopeSignerCase{
	{name: "value owner", signer: func(ss scopeSigners) string { return ss.valueOwner }},
	{name: "required PARTY_TYPE_OWNER data owner", signer: func(ss scopeSigners) string { return ss.ownerParty }},
	{name: "required data owner with another role", signer: func(ss scopeSigners) string { return ss.otherParty }},
	{name: "optional data owner", signer: func(ss scopeSigners) string { return ss.optionalParty }, expErr: scopeSignerErr},
	{name: "stranger", signer: func(ss scopeSigners) string { return ss.stranger }, expErr: scopeSignerErr},
}

// TestRegisterNFT_ScopeSigners verifies that a scope may be registered by its value owner or any of
// its required data owners, whatever their role, but not by an optional data owner.
func (s *KeeperTestSuite) TestRegisterNFT_ScopeSigners() {
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	for _, tc := range scopeSignerCases {
		s.Run(tc.name, func() {
			ss := s.newScopeWithSigners()
			signer := tc.signer(ss)

			err := s.runTx(func(ctx sdk.Context) error {
				_, err := msgServer.RegisterNFT(ctx, &types.MsgRegisterNFT{
					Signer: signer,
					Key:    ss.key(),
					Roles:  []types.RolesEntry{{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{signer}}},
				})
				return err
			})
			entry, getErr := s.app.RegistryKeeper.GetRegistry(s.ctx, ss.key())
			s.Require().NoError(getErr)
			if tc.expErr != "" {
				s.Require().ErrorIs(err, types.ErrUnauthorized)
				s.Require().ErrorContains(err, tc.expErr)
				s.Require().Nil(entry, "the entry must not be created")
				return
			}
			s.Require().NoError(err)
			s.Require().NotNil(entry, "the entry must be created")
		})
	}
}

// TestAssociateRegistryClass_ScopeSigners verifies that a registry class may be associated with a
// scope entry that has none by the scope's value owner or any of its required data owners, but not
// by an optional data owner or a CONTROLLER that is neither.
func (s *KeeperTestSuite) TestAssociateRegistryClass_ScopeSigners() {
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	controller := genAddr()
	cases := slices.Concat(scopeSignerCases, []scopeSignerCase{{
		name:   "controller",
		signer: func(scopeSigners) string { return controller },
		expErr: scopeSignerErr,
	}})
	for _, tc := range cases {
		s.Run(tc.name, func() {
			ss := s.newScopeWithSigners()
			s.Require().NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, types.RegistryClass{
				RegistryClassId: "scope-class-" + ss.scopeID, AssetClassId: ss.specID, Maintainer: genAddr(),
				RoleAuthorizations: types.ControllerRoleAuthorizations(),
			}))
			s.Require().NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, ss.key(), []types.RolesEntry{
				{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{controller}},
			}, ""))

			err := s.runTx(func(ctx sdk.Context) error {
				_, err := msgServer.AssociateRegistryClass(ctx, &types.MsgAssociateRegistryClass{
					Signer: tc.signer(ss), Key: ss.key(), RegistryClassId: "scope-class-" + ss.scopeID,
				})
				return err
			})
			if tc.expErr != "" {
				s.Require().ErrorIs(err, types.ErrUnauthorized)
				s.Require().ErrorContains(err, tc.expErr)
				s.requireRegistryClassID(ss.key(), "")
				return
			}
			s.Require().NoError(err)
			s.requireRegistryClassID(ss.key(), "scope-class-"+ss.scopeID)
		})
	}
}

// TestAssociateRegistryClass_ScopeDataOwnerCannotReplaceClass verifies that the scope's value owner
// and required data owners cannot replace a registry class already associated with the entry.
func (s *KeeperTestSuite) TestAssociateRegistryClass_ScopeDataOwnerCannotReplaceClass() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	ss := s.newScopeWithSigners()
	maintainer := genAddr()
	for id, m := range map[string]string{"class-a": maintainer, "class-b": ss.ownerParty} {
		require.NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, types.RegistryClass{
			RegistryClassId: id, AssetClassId: ss.specID, Maintainer: m,
		}))
	}
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, ss.key(), nil, "class-a"))

	for _, signer := range []string{ss.valueOwner, ss.ownerParty, ss.otherParty} {
		err := s.runTx(func(ctx sdk.Context) error {
			_, err := msgServer.AssociateRegistryClass(ctx, &types.MsgAssociateRegistryClass{
				Signer: signer, Key: ss.key(), RegistryClassId: "class-b",
			})
			return err
		})
		require.ErrorContains(err, `is not the maintainer of registry class "class-a"`, "signer %s", signer)
		s.requireRegistryClassID(ss.key(), "class-a")
	}
}

// TestRegistryBulkUpdate_ScopeDataOwner verifies that a scope's required data owner may create a new
// entry with a bulk update, like with RegisterNFT, but may not update an existing entry.
func (s *KeeperTestSuite) TestRegistryBulkUpdate_ScopeDataOwner() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	ss := s.newScopeWithSigners()

	bulkUpdate := func(signer string, servicers ...string) error {
		return s.runTx(func(ctx sdk.Context) error {
			_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
				Signer: signer,
				Entries: []types.RegistryEntry{{
					Key:   ss.key(),
					Roles: []types.RolesEntry{{Role: types.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: servicers}},
				}},
			})
			return err
		})
	}
	servicers := func() []string {
		entry, err := s.app.RegistryKeeper.GetRegistry(s.ctx, ss.key())
		require.NoError(err)
		if entry == nil {
			return nil
		}
		return entry.GetRoleAddrs(types.RegistryRole_REGISTRY_ROLE_SERVICER)
	}

	err := bulkUpdate(ss.optionalParty, ss.optionalParty)
	require.ErrorContains(err, scopeSignerErr, "an optional data owner creating the entry")
	require.Nil(servicers(), "the entry must not be created")

	require.NoError(bulkUpdate(ss.otherParty, ss.otherParty), "a required data owner creating the entry")
	require.Equal([]string{ss.otherParty}, servicers())

	err = bulkUpdate(ss.otherParty, ss.stranger)
	require.ErrorContains(err, "signer does not own the NFT", "a required data owner updating the entry")
	require.Equal([]string{ss.otherParty}, servicers())

	require.NoError(bulkUpdate(ss.valueOwner, ss.stranger), "the value owner updating the entry")
	require.Equal([]string{ss.stranger}, servicers())
}
