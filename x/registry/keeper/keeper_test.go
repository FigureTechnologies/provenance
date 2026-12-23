package keeper_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/suite"

	"cosmossdk.io/collections"
	"cosmossdk.io/x/nft"

	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"

	nftkeeper "cosmossdk.io/x/nft/keeper"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/query"

	"github.com/provenance-io/provenance/app"
	"github.com/provenance-io/provenance/testutil/assertions"
	metadatatypes "github.com/provenance-io/provenance/x/metadata/types"
	"github.com/provenance-io/provenance/x/registry/keeper"
	"github.com/provenance-io/provenance/x/registry/types"
)

type KeeperTestSuite struct {
	suite.Suite

	app *app.App
	ctx sdk.Context

	pubkey1   cryptotypes.PubKey
	user1     string
	user1Addr sdk.AccAddress

	pubkey2   cryptotypes.PubKey
	user2     string
	user2Addr sdk.AccAddress

	nftKeeper nftkeeper.Keeper

	validNFTClass nft.Class
	validNFT      nft.NFT
}

func TestKeeperTestSuite(t *testing.T) {
	suite.Run(t, new(KeeperTestSuite))
}

func (s *KeeperTestSuite) SetupTest() {
	s.app = app.Setup(s.T())
	s.nftKeeper = s.app.NFTKeeper

	s.ctx = s.app.BaseApp.NewContextLegacy(false, cmtproto.Header{Time: time.Now()})

	s.pubkey1 = secp256k1.GenPrivKey().PubKey()
	s.user1Addr = sdk.AccAddress(s.pubkey1.Address())
	s.user1 = s.user1Addr.String()

	s.pubkey2 = secp256k1.GenPrivKey().PubKey()
	s.user2Addr = sdk.AccAddress(s.pubkey2.Address())
	s.user2 = s.user2Addr.String()

	s.ctx = s.ctx.WithBlockTime(time.Now())

	s.validNFTClass = nft.Class{
		Id: "test-nft-class-id",
	}
	s.nftKeeper.SaveClass(s.ctx, s.validNFTClass)

	s.validNFT = nft.NFT{
		ClassId: s.validNFTClass.Id,
		Id:      "test-nft-id",
	}
	s.nftKeeper.Mint(s.ctx, s.validNFT, s.user1Addr)
}

func (s *KeeperTestSuite) TestCreateDefaultRegistry() {
	// Test successful creation
	key := &types.RegistryKey{
		AssetClassId: "default-registry-class",
		NftId:        "default-registry-nft",
	}

	err := s.app.RegistryKeeper.CreateDefaultRegistry(s.ctx, s.user1, key)
	s.Require().NoError(err)

	// Verify registry was created with default roles
	entry, err := s.app.RegistryKeeper.GetRegistry(s.ctx, key)
	s.Require().NoError(err)
	s.Require().NotNil(entry)
	s.Require().Equal(key, entry.Key)
	s.Require().Len(entry.Roles, 1)
	s.Require().Equal(types.RegistryRole_REGISTRY_ROLE_ORIGINATOR, entry.Roles[0].Role)
	s.Require().Equal([]string{s.user1}, entry.Roles[0].Addresses)

	// Test duplicate creation not allowed.
	expDupErr := "registry already exists for key: \"" + key.String() + "\": registry already exists"
	err = s.app.RegistryKeeper.CreateDefaultRegistry(s.ctx, s.user1, key)
	s.Require().EqualError(err, expDupErr)
}

func (s *KeeperTestSuite) TestCreateRegistry() {
	// Test successful creation with different key
	key := &types.RegistryKey{
		AssetClassId: "create-registry-class",
		NftId:        "create-registry-nft",
	}
	roles := []types.RolesEntry{
		{
			Role:      types.RegistryRole_REGISTRY_ROLE_ORIGINATOR,
			Addresses: []string{s.user1Addr.String()},
		},
		{
			Role:      types.RegistryRole_REGISTRY_ROLE_SERVICER,
			Addresses: []string{s.user1Addr.String()},
		},
	}

	err := s.app.RegistryKeeper.CreateRegistry(s.ctx, key, roles, "")
	s.Require().NoError(err)

	// Verify registry was created
	entry, err := s.app.RegistryKeeper.GetRegistry(s.ctx, key)
	s.Require().NoError(err)
	s.Require().NotNil(entry)
	s.Require().Equal(key, entry.Key)
	s.Require().Equal(roles, entry.Roles)

	// Test duplicate creation not allowed.
	expDupErr := "registry already exists for key: \"" + key.String() + "\": registry already exists"
	err = s.app.RegistryKeeper.CreateRegistry(s.ctx, key, roles, "")
	s.Require().EqualError(err, expDupErr)
}

// TestCreateRegistry_RejectsInvalidClassReference verifies the keeper-layer invariant that an entry
// may only be created with a registry class id that exists and is scoped to the entry's asset class.
// This guards against invalid state introduced via direct keeper calls that bypass msg/genesis.
func (s *KeeperTestSuite) TestCreateRegistry_RejectsInvalidClassReference() {
	key := &types.RegistryKey{
		AssetClassId: s.validNFTClass.Id,
		NftId:        "create-registry-bad-class-nft",
	}

	// A nil key must be rejected rather than panic.
	err := s.app.RegistryKeeper.CreateRegistry(s.ctx, nil, nil, "")
	s.Require().EqualError(err, "registry key must not be nil")

	// Referencing a class that does not exist must fail closed.
	err = s.app.RegistryKeeper.CreateRegistry(s.ctx, key, nil, "missing-class")
	s.Require().ErrorIs(err, types.NewErrCodeRegistryClassNotFound("missing-class"))

	// The entry must not have been written.
	entry, err := s.app.RegistryKeeper.GetRegistry(s.ctx, key)
	s.Require().NoError(err)
	s.Require().Nil(entry)
}

// TestRoleAuthorizationsForEntry_FailsClosedOnMissingClass verifies that resolving authorization for
// an entry whose registry class id is absent from state fails closed: the role-change message
// returns a deterministic error (rather than panicking or silently downgrading to the params/legacy
// authorization tier), so an inconsistent store cannot halt block processing.
func (s *KeeperTestSuite) TestRoleAuthorizationsForEntry_FailsClosedOnMissingClass() {
	key := &types.RegistryKey{
		AssetClassId: s.validNFTClass.Id,
		NftId:        "fail-closed-missing-class-nft",
	}
	// Seed the entry directly to bypass CreateRegistry's validation, simulating corrupt state or a
	// class that was removed after the entry referenced it.
	s.Require().NoError(s.app.RegistryKeeper.SetRegistry(s.ctx, types.RegistryEntry{
		Key:             key,
		RegistryClassId: "missing-class",
	}))

	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	_, err := msgServer.GrantRole(s.ctx, &types.MsgGrantRole{
		Signer:    s.user1,
		Key:       key,
		Role:      types.RegistryRole_REGISTRY_ROLE_SERVICER,
		Addresses: []string{s.user1},
	})
	s.Require().ErrorIs(err, types.NewErrCodeRegistryClassNotFound("missing-class"))
}

func (s *KeeperTestSuite) TestGrantRole() {
	// Create a base registry for testing
	baseKey := &types.RegistryKey{
		AssetClassId: s.validNFTClass.Id,
		NftId:        s.validNFT.Id,
	}
	baseRoles := []types.RolesEntry{
		{
			Role:      types.RegistryRole_REGISTRY_ROLE_ORIGINATOR,
			Addresses: []string{s.user1Addr.String()},
		},
	}
	err := s.app.RegistryKeeper.CreateRegistry(s.ctx, baseKey, baseRoles, "")
	s.Require().NoError(err)

	tests := []struct {
		name           string
		key            *types.RegistryKey
		role           types.RegistryRole
		addr           []string
		expErr         error
		expErrContains []string
		expHasRole     bool
		expAddr        string
	}{
		{
			name:       "successful role grant",
			key:        baseKey,
			role:       types.RegistryRole_REGISTRY_ROLE_SERVICER,
			addr:       []string{s.user2Addr.String()},
			expErr:     nil,
			expHasRole: true,
			expAddr:    s.user2Addr.String(),
		},
		{
			name:       "granting multiple addresses",
			key:        baseKey,
			role:       types.RegistryRole_REGISTRY_ROLE_CONTROLLER,
			addr:       []string{s.user1Addr.String(), s.user2Addr.String()},
			expErr:     nil,
			expHasRole: true,
			expAddr:    s.user1Addr.String(),
		},
		{
			name: "non-existent registry",
			key: &types.RegistryKey{
				AssetClassId: "nonexistent",
				NftId:        "nonexistent",
			},
			role:           types.RegistryRole_REGISTRY_ROLE_SERVICER,
			addr:           []string{s.user2Addr.String()},
			expErr:         types.ErrRegistryNotFound,
			expErrContains: []string{"registry not found"},
		},
		{
			name:           "address already has role",
			key:            baseKey,
			role:           types.RegistryRole_REGISTRY_ROLE_SERVICER,
			addr:           []string{s.user2Addr.String()},
			expErr:         types.ErrAddressAlreadyHasRole,
			expErrContains: []string{"already has role"},
		},
		{
			name:           "invalid role",
			key:            baseKey,
			role:           types.RegistryRole_REGISTRY_ROLE_UNSPECIFIED,
			addr:           []string{s.user2Addr.String()},
			expErr:         types.ErrInvalidRole,
			expErrContains: []string{"invalid role"},
		},
	}

	for _, tc := range tests {
		s.Run(tc.name, func() {
			err := s.app.RegistryKeeper.GrantRole(s.ctx, tc.key, tc.role, tc.addr)
			if tc.expErr != nil {
				s.Require().Error(err)
				s.Require().ErrorIs(err, tc.expErr)
				assertions.RequireErrorContents(s.T(), err, tc.expErrContains)
			} else {
				s.Require().NoError(err)

				// Verify role was granted
				hasRole, err := s.app.RegistryKeeper.HasRole(s.ctx, tc.key, tc.role, tc.expAddr)
				s.Require().NoError(err)
				s.Require().Equal(tc.expHasRole, hasRole)
			}
		})
	}
}

func (s *KeeperTestSuite) TestRevokeRole() {
	// Create a base registry for testing
	baseKey := &types.RegistryKey{
		AssetClassId: s.validNFTClass.Id,
		NftId:        s.validNFT.Id,
	}
	baseRoles := []types.RolesEntry{
		{
			Role:      types.RegistryRole_REGISTRY_ROLE_ORIGINATOR,
			Addresses: []string{s.user1Addr.String(), s.user2Addr.String()},
		},
		{
			Role:      types.RegistryRole_REGISTRY_ROLE_SERVICER,
			Addresses: []string{s.user1Addr.String(), s.user2Addr.String()},
		},
	}
	err := s.app.RegistryKeeper.CreateRegistry(s.ctx, baseKey, baseRoles, "")
	s.Require().NoError(err)

	tests := []struct {
		name           string
		key            *types.RegistryKey
		role           types.RegistryRole
		addr           []string
		expErr         error
		expErrContains []string
		expHasRole     bool
		checkAddr      string
	}{
		{
			name:       "successful role revocation for one address",
			key:        baseKey,
			role:       types.RegistryRole_REGISTRY_ROLE_ORIGINATOR,
			addr:       []string{s.user2Addr.String()},
			expErr:     nil,
			expHasRole: false,
			checkAddr:  s.user2Addr.String(),
		},
		{
			name:       "revoking multiple addresses",
			key:        baseKey,
			role:       types.RegistryRole_REGISTRY_ROLE_SERVICER,
			addr:       []string{s.user1Addr.String(), s.user2Addr.String()},
			expErr:     nil,
			expHasRole: false,
			checkAddr:  s.user1Addr.String(),
		},
		{
			name: "non-existent registry",
			key: &types.RegistryKey{
				AssetClassId: "nonexistent",
				NftId:        "nonexistent",
			},
			role:           types.RegistryRole_REGISTRY_ROLE_ORIGINATOR,
			addr:           []string{s.user2Addr.String()},
			expErr:         types.ErrRegistryNotFound,
			expErrContains: []string{"registry not found"},
		},
		{
			name:           "invalid role",
			key:            baseKey,
			role:           types.RegistryRole_REGISTRY_ROLE_UNSPECIFIED,
			addr:           []string{s.user2Addr.String()},
			expErr:         types.ErrInvalidRole,
			expErrContains: []string{"invalid role"},
		},
	}

	for _, tc := range tests {
		s.Run(tc.name, func() {
			err := s.app.RegistryKeeper.RevokeRole(s.ctx, tc.key, tc.role, tc.addr)
			if tc.expErr != nil {
				s.Require().Error(err)
				s.Require().ErrorIs(err, tc.expErr)
				assertions.RequireErrorContents(s.T(), err, tc.expErrContains)
			} else {
				s.Require().NoError(err)

				// Verify role was revoked
				hasRole, err := s.app.RegistryKeeper.HasRole(s.ctx, tc.key, tc.role, tc.checkAddr)
				s.Require().NoError(err)
				s.Require().Equal(tc.expHasRole, hasRole)
			}
		})
	}
}

// TestGrantAndRevokeRole_ManyAddresses checks the exact addresses stored for a role after granting
// or revoking with lots of existing and provided addresses.
func (s *KeeperTestSuite) TestGrantAndRevokeRole_ManyAddresses() {
	servicer := types.RegistryRole_REGISTRY_ROLE_SERVICER
	addrs := func(start, end int) []string {
		rv := make([]string, 0, end-start)
		for i := start; i < end; i++ {
			rv = append(rv, sdk.AccAddress(fmt.Sprintf("role_addr_%04d______", i)).String())
		}
		return rv
	}
	// everyOther returns every other address in the provided list, starting with the one at the given index.
	everyOther := func(vals []string, start int) []string {
		var rv []string
		for i := start; i < len(vals); i += 2 {
			rv = append(rv, vals[i])
		}
		return rv
	}

	tests := []struct {
		name     string
		existing []string
		toGrant  []string
		toRevoke []string
		expErr   error
		expAddrs []string
	}{
		{
			name:     "grant: many new addresses to a role with many existing",
			existing: addrs(0, 100),
			toGrant:  addrs(100, 150),
			expAddrs: addrs(0, 150),
		},
		{
			name:     "grant: last new address already has the role",
			existing: addrs(0, 100),
			toGrant:  append(addrs(100, 149), addrs(99, 100)...),
			expErr:   types.ErrAddressAlreadyHasRole,
			expAddrs: addrs(0, 100),
		},
		{
			name:     "revoke: every other address from many",
			existing: addrs(0, 100),
			toRevoke: everyOther(addrs(0, 100), 1),
			expAddrs: everyOther(addrs(0, 100), 0),
		},
		{
			name:     "revoke: many addresses given in reverse order",
			existing: addrs(0, 100),
			toRevoke: []string{addrs(90, 91)[0], addrs(50, 51)[0], addrs(10, 11)[0], addrs(0, 1)[0]},
			expAddrs: func() []string {
				rv := addrs(1, 10)
				rv = append(rv, addrs(11, 50)...)
				rv = append(rv, addrs(51, 90)...)
				return append(rv, addrs(91, 100)...)
			}(),
		},
		{
			name:     "revoke: one address does not have the role",
			existing: addrs(0, 100),
			toRevoke: append(addrs(0, 49), addrs(100, 101)...),
			expErr:   types.ErrAddressDoesNotHaveRole,
			expAddrs: addrs(0, 100),
		},
		{
			name:     "revoke: all addresses",
			existing: addrs(0, 100),
			toRevoke: addrs(0, 100),
			expAddrs: nil,
		},
	}

	for i, tc := range tests {
		s.Run(tc.name, func() {
			key := &types.RegistryKey{AssetClassId: "many-addrs-class", NftId: fmt.Sprintf("many-addrs-nft-%d", i)}
			originator := types.RolesEntry{Role: types.RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{s.user1}}
			err := s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{originator, {Role: servicer, Addresses: tc.existing}}, "")
			s.Require().NoError(err, "setup: CreateRegistry")

			if len(tc.toGrant) > 0 {
				err = s.app.RegistryKeeper.GrantRole(s.ctx, key, servicer, tc.toGrant)
			} else {
				err = s.app.RegistryKeeper.RevokeRole(s.ctx, key, servicer, tc.toRevoke)
			}
			if tc.expErr != nil {
				s.Require().ErrorIs(err, tc.expErr)
			} else {
				s.Require().NoError(err)
			}

			entry, err := s.app.RegistryKeeper.GetRegistry(s.ctx, key)
			s.Require().NoError(err, "GetRegistry")
			s.Require().NotNil(entry, "GetRegistry result")
			s.Assert().Equal(tc.expAddrs, entry.GetRoleAddrs(servicer), "addresses with the servicer role")
			s.Assert().Equal([]string{s.user1}, entry.GetRoleAddrs(types.RegistryRole_REGISTRY_ROLE_ORIGINATOR), "addresses with the originator role")
		})
	}
}

func (s *KeeperTestSuite) TestHasRole() {
	// Create a base registry for testing
	baseKey := &types.RegistryKey{
		AssetClassId: s.validNFTClass.Id,
		NftId:        s.validNFT.Id,
	}
	baseRoles := []types.RolesEntry{
		{
			Role:      types.RegistryRole_REGISTRY_ROLE_ORIGINATOR,
			Addresses: []string{s.user1Addr.String()},
		},
	}
	err := s.app.RegistryKeeper.CreateRegistry(s.ctx, baseKey, baseRoles, "")
	s.Require().NoError(err)

	tests := []struct {
		name       string
		key        *types.RegistryKey
		role       types.RegistryRole
		address    string
		expHasRole bool
		expErr     string
	}{
		{
			name:       "has role",
			key:        baseKey,
			role:       types.RegistryRole_REGISTRY_ROLE_ORIGINATOR,
			address:    s.user1Addr.String(),
			expHasRole: true,
			expErr:     "",
		},
		{
			name:       "doesn't have role",
			key:        baseKey,
			role:       types.RegistryRole_REGISTRY_ROLE_SERVICER,
			address:    s.user2Addr.String(),
			expHasRole: false,
			expErr:     "",
		},
		{
			name: "non-existent registry",
			key: &types.RegistryKey{
				AssetClassId: "nonexistent",
				NftId:        "nonexistent",
			},
			role:       types.RegistryRole_REGISTRY_ROLE_ORIGINATOR,
			address:    s.user1Addr.String(),
			expHasRole: false,
			expErr:     "collections: not found",
		},
	}

	for _, tc := range tests {
		s.Run(tc.name, func() {
			hasRole, err := s.app.RegistryKeeper.HasRole(s.ctx, tc.key, tc.role, tc.address)
			if tc.expErr != "" {
				assertions.RequireErrorContents(s.T(), err, []string{tc.expErr})
			} else {
				assertions.RequireErrorContents(s.T(), err, nil)
				s.Require().Equal(tc.expHasRole, hasRole)
			}
		})
	}
}

func (s *KeeperTestSuite) TestGetRegistry() {
	// Create a base registry for testing
	baseKey := &types.RegistryKey{
		AssetClassId: s.validNFTClass.Id,
		NftId:        s.validNFT.Id,
	}
	baseRoles := []types.RolesEntry{
		{
			Role:      types.RegistryRole_REGISTRY_ROLE_ORIGINATOR,
			Addresses: []string{s.user1Addr.String()},
		},
	}
	err := s.app.RegistryKeeper.CreateRegistry(s.ctx, baseKey, baseRoles, "")
	s.Require().NoError(err)

	tests := []struct {
		name     string
		key      *types.RegistryKey
		expErr   string
		expKey   *types.RegistryKey
		expRoles []types.RolesEntry
	}{
		{
			name:     "get existing registry",
			key:      baseKey,
			expErr:   "",
			expKey:   baseKey,
			expRoles: baseRoles,
		},
		{
			name: "get non-existent registry",
			key: &types.RegistryKey{
				AssetClassId: "nonexistent",
				NftId:        "nonexistent",
			},
			expErr:   "",
			expKey:   nil,
			expRoles: nil,
		},
	}

	for _, tc := range tests {
		s.Run(tc.name, func() {
			entry, err := s.app.RegistryKeeper.GetRegistry(s.ctx, tc.key)
			if tc.expErr != "" {
				assertions.RequireErrorContents(s.T(), err, []string{tc.expErr})
				s.Require().Nil(entry)
			} else {
				assertions.RequireErrorContents(s.T(), err, nil)
				if tc.expKey != nil {
					s.Require().NotNil(entry)
					s.Require().Equal(tc.expKey, entry.Key)
					s.Require().Equal(tc.expRoles, entry.Roles)
				} else {
					s.Require().Nil(entry)
				}
			}
		})
	}
}

func (s *KeeperTestSuite) TestGetRegistries() {
	// Initially no registries
	regs, _, err := s.app.RegistryKeeper.GetRegistries(s.ctx, nil, "")
	s.Require().NoError(err)
	s.Require().Len(regs, 0)

	// Create test data
	roles := []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{s.user1Addr.String()}},
	}
	keys := []*types.RegistryKey{
		{AssetClassId: "aclass", NftId: "nft1"},
		{AssetClassId: "aclass", NftId: "nft2"},
		{AssetClassId: "bclass", NftId: "nft1"},
		{AssetClassId: "bclass", NftId: "nft2"},
		{AssetClassId: "cclass", NftId: "nft1"},
		{AssetClassId: "dclass", NftId: "nft1"},
		{AssetClassId: "eclass", NftId: "nft1"},
	}
	for _, k := range keys {
		s.Require().NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, k, roles, ""))
	}

	// Helper to get key strings in order
	keyStrs := func(es []types.RegistryEntry) []string {
		out := make([]string, len(es))
		for i, e := range es {
			out[i] = e.Key.String()
		}
		return out
	}

	// Test comprehensive pagination scenarios
	tests := []struct {
		name          string
		pageRequest   *query.PageRequest
		assetClassId  string
		expectedCount int
	}{
		{
			name:          "get all registries without pagination",
			pageRequest:   nil,
			assetClassId:  "",
			expectedCount: len(keys),
		},
		{
			name:          "get all registries with count total",
			pageRequest:   &query.PageRequest{CountTotal: true},
			assetClassId:  "",
			expectedCount: len(keys),
		},
		{
			name:          "get registries with limit 3",
			pageRequest:   &query.PageRequest{Limit: 3, CountTotal: true},
			assetClassId:  "",
			expectedCount: 3,
		},
		{
			name:          "get registries with offset 2 and limit 3",
			pageRequest:   &query.PageRequest{Offset: 2, Limit: 3, CountTotal: true},
			assetClassId:  "",
			expectedCount: 3,
		},
		{
			name:          "get registries with offset 5 and limit 5",
			pageRequest:   &query.PageRequest{Offset: 5, Limit: 5, CountTotal: true},
			assetClassId:  "",
			expectedCount: 2, // Only 2 remaining after offset 5
		},
		{
			name:          "get registries with offset beyond total count",
			pageRequest:   &query.PageRequest{Offset: 10, Limit: 5, CountTotal: true},
			assetClassId:  "",
			expectedCount: 0,
		},
		{
			name:          "get registries with large limit",
			pageRequest:   &query.PageRequest{Limit: 100, CountTotal: true},
			assetClassId:  "",
			expectedCount: len(keys),
		},
		{
			name:          "get registries with reverse order",
			pageRequest:   &query.PageRequest{Limit: uint64(len(keys)), Reverse: true, CountTotal: true},
			assetClassId:  "",
			expectedCount: len(keys),
		},
		{
			name:          "filter by asset class 'aclass'",
			pageRequest:   &query.PageRequest{CountTotal: true},
			assetClassId:  "aclass",
			expectedCount: 2, // aclass has 2 NFTs
		},
		{
			name:          "filter by asset class 'bclass' with limit 1",
			pageRequest:   &query.PageRequest{Limit: 1, CountTotal: true},
			assetClassId:  "bclass",
			expectedCount: 1,
		},
		{
			name:          "filter by non-existent asset class",
			pageRequest:   &query.PageRequest{CountTotal: true},
			assetClassId:  "nonexistent",
			expectedCount: 0,
		},
	}

	// Get baseline data for comparison
	allRegs, _, err := s.app.RegistryKeeper.GetRegistries(s.ctx, nil, "")
	s.Require().NoError(err)
	s.Require().Len(allRegs, len(keys))

	for _, tc := range tests {
		s.Run(tc.name, func() {
			regs, pageRes, err := s.app.RegistryKeeper.GetRegistries(s.ctx, tc.pageRequest, tc.assetClassId)
			assertions.RequireErrorContents(s.T(), err, nil)
			s.Require().NotNil(regs)
			s.Require().Len(regs, tc.expectedCount)

			// Verify pagination response if CountTotal was requested
			if tc.pageRequest != nil && tc.pageRequest.CountTotal {
				s.Require().NotNil(pageRes)
				if tc.assetClassId == "" && tc.expectedCount > 0 {
					// For queries without asset class filter, verify total count
					s.Require().Equal(uint64(len(keys)), pageRes.Total)
				}
			}

			// Verify all returned registries are valid
			for _, reg := range regs {
				s.Require().NotNil(reg.Key)
				s.Require().NotEmpty(reg.Key.AssetClassId)
				s.Require().NotEmpty(reg.Key.NftId)
				s.Require().NotEmpty(reg.Roles)

				// If filtering by asset class, verify all results match
				if tc.assetClassId != "" {
					s.Require().Equal(tc.assetClassId, reg.Key.AssetClassId)
				}
			}

			// Verify ordering for reverse tests
			if tc.pageRequest != nil && tc.pageRequest.Reverse && tc.assetClassId == "" {
				// For reverse order test, verify ordering is actually reversed
				if len(regs) > 1 {
					// Compare first and last elements to ensure reverse ordering
					allKeys := keyStrs(allRegs)
					resultKeys := keyStrs(regs)
					s.Require().Equal(allKeys[len(allKeys)-1], resultKeys[0], "first element should be last in original order")
				}
			}

			// Verify deterministic ordering by running the same query twice
			regs2, _, err2 := s.app.RegistryKeeper.GetRegistries(s.ctx, tc.pageRequest, tc.assetClassId)
			assertions.RequireErrorContents(s.T(), err2, nil)
			s.Require().Equal(keyStrs(regs), keyStrs(regs2), "results should be deterministic")
		})
	}

	// Test pagination consistency - verify that paginated results match complete results
	s.Run("pagination consistency", func() {
		// Get all results without pagination
		allRegs, _, err := s.app.RegistryKeeper.GetRegistries(s.ctx, &query.PageRequest{CountTotal: true}, "")
		assertions.RequireErrorContents(s.T(), err, nil)

		// Get results in pages of 2
		var paginatedRegs []types.RegistryEntry
		pageSize := uint64(2)
		offset := uint64(0)

		for {
			pageRegs, _, err := s.app.RegistryKeeper.GetRegistries(s.ctx, &query.PageRequest{
				Offset:     offset,
				Limit:      pageSize,
				CountTotal: true,
			}, "")
			assertions.RequireErrorContents(s.T(), err, nil)

			if len(pageRegs) == 0 {
				break
			}

			paginatedRegs = append(paginatedRegs, pageRegs...)
			offset += pageSize
		}

		// Verify paginated results match complete results
		s.Require().Equal(len(allRegs), len(paginatedRegs), "paginated results should have same count as complete results")
		s.Require().Equal(keyStrs(allRegs), keyStrs(paginatedRegs), "paginated results should match complete results in order")
	})
}

func (s *KeeperTestSuite) GenesisTest() {
	k := s.app.RegistryKeeper

	genesis1 := k.ExportGenesis(s.ctx)

	// Clear the state
	k.Registry.Clear(s.ctx, nil)

	// Import the genesis state
	k.InitGenesis(s.ctx, genesis1)

	// Export the genesis state
	genesis2 := k.ExportGenesis(s.ctx)

	// Compare the two genesis states
	s.Require().Equal(genesis1, genesis2)
}

// TestUnregisterNFT_WithoutRegistryClass verifies that an entry without a registry class can be
// unregistered by the NFT owner, whether or not a CONTROLLER is set, and not by the controller.
func (s *KeeperTestSuite) TestUnregisterNFT_WithoutRegistryClass() {
	key := &types.RegistryKey{
		AssetClassId: s.validNFTClass.Id,
		NftId:        s.validNFT.Id,
	}
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)

	// No controller set: NFT owner (user1) can unregister.
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{}, ""))
	_, err := msgServer.UnregisterNFT(s.ctx, &types.MsgUnregisterNFT{Signer: s.user1, Key: key})
	require.NoError(err, "NFT owner must be able to unregister when no controller is set")

	// Register with user2 as CONTROLLER. user1 still owns the NFT.
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user2}},
	}, ""))

	// user2 (controller, not NFT owner) is rejected.
	_, err = msgServer.UnregisterNFT(s.ctx, &types.MsgUnregisterNFT{Signer: s.user2, Key: key})
	require.ErrorIs(err, types.ErrUnauthorized, "a controller that does not own the NFT must be rejected")

	// user1 (NFT owner, not controller) can unregister.
	_, err = msgServer.UnregisterNFT(s.ctx, &types.MsgUnregisterNFT{Signer: s.user1, Key: key})
	require.NoError(err, "the NFT owner must be able to unregister even when a controller is set")

	entry, err := s.app.RegistryKeeper.GetRegistry(s.ctx, key)
	require.NoError(err)
	require.Nil(entry, "registry entry must be gone after unregistration")
}

// TestUnregisterNFT_ScopeWithoutRegistryClass verifies that a scope entry without a registry class
// can be unregistered by the scope's value owner or a required data owner, but not by an optional
// data owner or a controller.
func (s *KeeperTestSuite) TestUnregisterNFT_ScopeWithoutRegistryClass() {
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	valueOwner, requiredOwner, optionalOwner, controller := genAddr(), genAddr(), genAddr(), genAddr()

	scopeID := metadatatypes.ScopeMetadataAddress(uuid.New())
	specID := metadatatypes.ScopeSpecMetadataAddress(uuid.New())
	scope := metadatatypes.NewScope(scopeID, specID, []metadatatypes.Party{
		{Address: requiredOwner, Role: metadatatypes.PartyType_PARTY_TYPE_ORIGINATOR},
		{Address: optionalOwner, Role: metadatatypes.PartyType_PARTY_TYPE_OWNER, Optional: true},
	}, nil, valueOwner, false)
	require.NoError(s.app.MetadataKeeper.SetScope(s.ctx, *scope))
	key := &types.RegistryKey{AssetClassId: specID.String(), NftId: scopeID.String()}

	unregister := func(signer string) error {
		return s.runTx(func(ctx sdk.Context) error {
			_, err := msgServer.UnregisterNFT(ctx, &types.MsgUnregisterNFT{Signer: signer, Key: key})
			return err
		})
	}

	for _, signer := range []string{valueOwner, requiredOwner} {
		require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{
			{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{controller}},
		}, ""))
		for _, rejected := range []string{optionalOwner, controller} {
			require.ErrorIs(unregister(rejected), types.ErrUnauthorized, "signer %s", rejected)
		}
		require.NoError(unregister(signer), "signer %s", signer)
	}
}

// TestUnregisterNFT_RequiresRegistryClassMaintainer verifies that only the registry class
// maintainer may unregister an entry that has a registry class, even if the NFT owner or a
// controller signs.
func (s *KeeperTestSuite) TestUnregisterNFT_RequiresRegistryClassMaintainer() {
	key := &types.RegistryKey{
		AssetClassId: s.validNFTClass.Id,
		NftId:        s.validNFT.Id,
	}
	require := s.Require()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)

	// user1 owns the NFT and is its CONTROLLER; user2 maintains the registry class.
	require.NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, types.RegistryClass{
		RegistryClassId:    "maintained-class",
		AssetClassId:       s.validNFTClass.Id,
		Maintainer:         s.user2,
		RoleAuthorizations: []types.RoleAuthorization{nftOwnerRolePolicy(types.RegistryRole_REGISTRY_ROLE_CONTROLLER)},
	}))
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user1}},
	}, "maintained-class"))

	_, err := msgServer.UnregisterNFT(s.ctx, &types.MsgUnregisterNFT{Signer: s.user1, Key: key})
	require.ErrorContains(err, `signer "`+s.user1+`" is not the maintainer of registry class "maintained-class"`,
		"the NFT owner and controller must be rejected")

	_, err = msgServer.UnregisterNFT(s.ctx, &types.MsgUnregisterNFT{Signer: s.user2, Key: key, Reason: "decommission"})
	require.NoError(err, "the registry class maintainer must be able to unregister")

	entry, err := s.app.RegistryKeeper.GetRegistry(s.ctx, key)
	require.NoError(err)
	require.Nil(entry, "registry entry must be gone after maintainer unregistration")

	// Unregistering an entry that does not exist fails.
	_, err = msgServer.UnregisterNFT(s.ctx, &types.MsgUnregisterNFT{Signer: s.user2, Key: key})
	require.ErrorContains(err, "registry not found")
}

// TestRegistryBulkUpdate_EnforcesRolePolicies verifies that RegistryBulkUpdate validates role
// changes through the authorization engine when updating existing entries, so it cannot bypass the
// same multi-party policies enforced by GrantRole / RevokeRole / SetRoles.
func (s *KeeperTestSuite) TestRegistryBulkUpdate_EnforcesRolePolicies() {
	key := &types.RegistryKey{
		AssetClassId: s.validNFTClass.Id,
		NftId:        s.validNFT.Id,
	}
	controllerRole := types.RegistryRole_REGISTRY_ROLE_CONTROLLER

	// Install the CONTROLLER policy so the authorization engine can enforce it.
	require := s.Require()
	require.NoError(s.app.RegistryKeeper.SetParams(s.ctx, types.Params{
		RoleAuthorizations: types.ControllerRoleAuthorizations(),
	}))
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{
		{Role: controllerRole, Addresses: []string{s.user1}},
	}, ""))

	// user1 (current controller + NFT owner) tries to transfer CONTROLLER to user2 without user2
	// co-signing. The CONTROLLER policy requires the incoming controller to sign; this must fail.
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	_, err := msgServer.RegistryBulkUpdate(s.ctx, &types.MsgRegistryBulkUpdate{
		Signer: s.user1,
		Entries: []types.RegistryEntry{
			{
				Key: key,
				Roles: []types.RolesEntry{
					{Role: controllerRole, Addresses: []string{s.user2}},
				},
			},
		},
	})
	require.Error(err, "BulkUpdate should reject controller transfer without incoming controller signature")
	require.Contains(err.Error(), "unauthorized")

	// The original entry must be unchanged.
	entry, err := s.app.RegistryKeeper.GetRegistry(s.ctx, key)
	require.NoError(err)
	require.Equal([]string{s.user1}, entry.GetRoleAddrs(controllerRole), "controller must remain user1")
}

// TestRegistryBulkUpdate_ResolvesPoliciesPerRegistryClass verifies that RegistryBulkUpdate applies
// each entry's own registry class policies when entries in one message use different classes.
func (s *KeeperTestSuite) TestRegistryBulkUpdate_ResolvesPoliciesPerRegistryClass() {
	require := s.Require()
	controllerRole := types.RegistryRole_REGISTRY_ROLE_CONTROLLER
	classKey := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}
	paramsKey := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: "test-nft-id-2"}
	require.NoError(s.nftKeeper.Mint(s.ctx, nft.NFT{ClassId: paramsKey.AssetClassId, Id: paramsKey.NftId}, s.user1Addr))

	// The params require the incoming controller to sign; the registry class allows the NFT owner
	// to change CONTROLLER alone.
	require.NoError(s.app.RegistryKeeper.SetParams(s.ctx, types.Params{
		RoleAuthorizations: types.ControllerRoleAuthorizations(),
	}))
	require.NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, types.RegistryClass{
		RegistryClassId:    "owner-managed",
		AssetClassId:       s.validNFTClass.Id,
		Maintainer:         s.user1,
		RoleAuthorizations: []types.RoleAuthorization{nftOwnerRolePolicy(controllerRole)},
	}))
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, classKey, []types.RolesEntry{
		{Role: controllerRole, Addresses: []string{s.user1}},
	}, "owner-managed"))
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, paramsKey, []types.RolesEntry{
		{Role: controllerRole, Addresses: []string{s.user1}},
	}, ""))

	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	transfer := func(key *types.RegistryKey, registryClassID string) types.RegistryEntry {
		return types.RegistryEntry{
			Key:             key,
			Roles:           []types.RolesEntry{{Role: controllerRole, Addresses: []string{s.user2}}},
			RegistryClassId: registryClassID,
		}
	}

	err := s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
			Signer:  s.user1,
			Entries: []types.RegistryEntry{transfer(classKey, "owner-managed"), transfer(paramsKey, "")},
		})
		return err
	})
	require.ErrorContains(err, "[1] unauthorized update for role CONTROLLER",
		"the second entry must be checked against the params policy, not the first entry's class")

	require.NoError(s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.RegistryBulkUpdate(ctx, &types.MsgRegistryBulkUpdate{
			Signer:  s.user1,
			Entries: []types.RegistryEntry{transfer(classKey, "owner-managed")},
		})
		return err
	}))
	entry, err := s.app.RegistryKeeper.GetRegistry(s.ctx, classKey)
	require.NoError(err)
	require.Equal([]string{s.user2}, entry.GetRoleAddrs(controllerRole))
}

// TestDeleteRegistry_ClearsPendingRoleChanges verifies that DeleteRegistry removes any pending
// role change records for the deleted entry so stale approvals cannot be replayed after
// re-registration.
func (s *KeeperTestSuite) TestDeleteRegistry_ClearsPendingRoleChanges() {
	key := &types.RegistryKey{
		AssetClassId: s.validNFTClass.Id,
		NftId:        s.validNFT.Id,
	}
	require := s.Require()

	// Install the CONTROLLER policy so the authorization engine can enforce it.
	require.NoError(s.app.RegistryKeeper.SetParams(s.ctx, types.Params{
		RoleAuthorizations: types.ControllerRoleAuthorizations(),
	}))

	// Register the NFT with user1 as CONTROLLER.
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user1}},
	}, ""))

	// Propose a controller change to user2. Because user2 (incoming controller) has not yet
	// co-signed, this creates a pending change record rather than applying immediately.
	changeID, applied, err := s.app.RegistryKeeper.ProposeRoleChange(s.ctx, s.user1, key, []types.RoleUpdate{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user2}},
	})
	require.NoError(err)
	require.False(applied, "change should be pending, not immediately applied")
	require.NotEmpty(changeID)

	// Confirm the pending change exists.
	pending, _, err := s.app.RegistryKeeper.GetPendingRoleChanges(s.ctx, nil, key)
	require.NoError(err)
	require.Len(pending, 1, "pending change should exist before delete")

	// Delete the registry entry.
	require.NoError(s.app.RegistryKeeper.DeleteRegistry(s.ctx, key))

	// The pending change must be gone: without this cleanup, re-registration of the same NFT would
	// allow the stale approvals to be replayed against the new entry.
	pending, _, err = s.app.RegistryKeeper.GetPendingRoleChanges(s.ctx, nil, key)
	require.NoError(err)
	require.Empty(pending, "pending changes must be cleared after delete")
}

// TestProposeRoleChange_LimitOnePerNFT verifies that only one pending role change can exist for a
// given NFT at a time. A second proposal for a different set of role updates must be rejected until
// the first is cancelled or applied.
func (s *KeeperTestSuite) TestProposeRoleChange_LimitOnePerNFT() {
	key := &types.RegistryKey{
		AssetClassId: s.validNFTClass.Id,
		NftId:        s.validNFT.Id,
	}
	require := s.Require()

	// Install the CONTROLLER policy.
	require.NoError(s.app.RegistryKeeper.SetParams(s.ctx, types.Params{
		RoleAuthorizations: types.ControllerRoleAuthorizations(),
	}))

	// Register with user1 as CONTROLLER.
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user1}},
	}, ""))

	// First proposal: transfer CONTROLLER to user2. Leaves a pending change (user2 must co-sign).
	_, applied, err := s.app.RegistryKeeper.ProposeRoleChange(s.ctx, s.user1, key, []types.RoleUpdate{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user2}},
	})
	require.NoError(err)
	require.False(applied)

	// Second proposal targeting the same role must be rejected while the first is pending.
	_, _, err = s.app.RegistryKeeper.ProposeRoleChange(s.ctx, s.user1, key, []types.RoleUpdate{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user1}},
	})
	require.Error(err, "second conflicting proposal should be rejected")
	require.Contains(err.Error(), "already targets role CONTROLLER for this NFT")

	// Re-proposing the same role updates (same ID) is allowed — it acts as a co-approval.
	_, _, err = s.app.RegistryKeeper.ProposeRoleChange(s.ctx, s.user2, key, []types.RoleUpdate{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user2}},
	})
	require.NoError(err, "co-approving the same pending change must be allowed")
}

// TestCancelRoleChange verifies that a pending role change can be cancelled by its proposer and
// that non-proposers are rejected.
func (s *KeeperTestSuite) TestCancelRoleChange() {
	key := &types.RegistryKey{
		AssetClassId: s.validNFTClass.Id,
		NftId:        s.validNFT.Id,
	}
	require := s.Require()

	require.NoError(s.app.RegistryKeeper.SetParams(s.ctx, types.Params{
		RoleAuthorizations: types.ControllerRoleAuthorizations(),
	}))
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user1}},
	}, ""))

	changeID, applied, err := s.app.RegistryKeeper.ProposeRoleChange(s.ctx, s.user1, key, []types.RoleUpdate{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user2}},
	})
	require.NoError(err)
	require.False(applied)

	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)

	// Non-proposer cannot cancel.
	_, err = msgServer.CancelRoleChange(s.ctx, &types.MsgCancelRoleChange{
		Signer:   s.user2,
		ChangeId: changeID,
	})
	require.Error(err)
	require.Contains(err.Error(), "unauthorized")

	// Proposer can cancel.
	_, err = msgServer.CancelRoleChange(s.ctx, &types.MsgCancelRoleChange{
		Signer:   s.user1,
		ChangeId: changeID,
	})
	require.NoError(err, "proposer must be able to cancel the pending change")

	// Change must be gone.
	change, err := s.app.RegistryKeeper.GetPendingRoleChange(s.ctx, changeID)
	require.NoError(err)
	require.Nil(change, "pending change must not exist after cancellation")
}

// runTx runs fn against a cached copy of the suite context and keeps its writes only if fn
// succeeds, mirroring how the SDK discards all state changes from a failed transaction.
func (s *KeeperTestSuite) runTx(fn func(ctx sdk.Context) error) error {
	cacheCtx, write := s.ctx.CacheContext()
	err := fn(cacheCtx)
	if err == nil {
		write()
	}
	return err
}

// setupExpiringControllerChange installs the CONTROLLER policy with a one hour pending change
// expiry, registers the suite NFT with user1 as CONTROLLER, has user1 propose a transfer to user2
// (which also needs user2's approval), and advances the block time past the expiry.
func (s *KeeperTestSuite) setupExpiringControllerChange() (*types.RegistryKey, []types.RoleUpdate, string) {
	key := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}
	roleUpdates := []types.RoleUpdate{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user2}},
	}
	s.Require().NoError(s.app.RegistryKeeper.SetParams(s.ctx, types.Params{
		RoleAuthorizations:  types.ControllerRoleAuthorizations(),
		PendingChangeExpiry: time.Hour,
	}))
	s.Require().NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user1}},
	}, ""))

	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)
	var changeID string
	s.Require().NoError(s.runTx(func(ctx sdk.Context) error {
		resp, err := msgServer.ProposeRoleChange(ctx, &types.MsgProposeRoleChange{Signer: s.user1, Key: key, RoleUpdates: roleUpdates})
		if err == nil {
			s.Require().False(resp.Applied)
			changeID = resp.ChangeId
		}
		return err
	}))

	s.ctx = s.ctx.WithBlockTime(s.ctx.BlockTime().Add(2 * time.Hour))
	return key, roleUpdates, changeID
}

// expirationIndexIDs returns the change ids in the pending role change expiration index.
func (s *KeeperTestSuite) expirationIndexIDs() []string {
	var ids []string
	err := s.app.RegistryKeeper.PendingRoleChangeExpirations.Walk(s.ctx, nil, func(key collections.Pair[int64, string]) (bool, error) {
		ids = append(ids, key.K2())
		return false, nil
	})
	s.Require().NoError(err)
	return ids
}

// TestPendingRoleChange_Expiry verifies that approving an expired pending change does not record
// the approval or apply the change, and that the expired record is removed in a way that survives
// the transaction boundary.
func (s *KeeperTestSuite) TestPendingRoleChange_Expiry() {
	require := s.Require()
	key, roleUpdates, changeID := s.setupExpiringControllerChange()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)

	var resp *types.MsgApproveRoleChangeResponse
	require.NoError(s.runTx(func(ctx sdk.Context) error {
		var err error
		resp, err = msgServer.ApproveRoleChange(ctx, &types.MsgApproveRoleChange{Signer: s.user2, ChangeId: changeID})
		return err
	}), "approving an expired change must not fail, so its removal is kept")
	require.True(resp.Expired)
	require.False(resp.Applied)

	change, err := s.app.RegistryKeeper.GetPendingRoleChange(s.ctx, changeID)
	require.NoError(err)
	require.Nil(change, "expired change must be removed after the transaction")
	require.Empty(s.expirationIndexIDs(), "removing the expired change must remove its expiration index entry")
	hasRole, err := s.app.RegistryKeeper.HasRole(s.ctx, key, types.RegistryRole_REGISTRY_ROLE_CONTROLLER, s.user1)
	require.NoError(err)
	require.True(hasRole, "an expired change must not be applied")

	// Approving again finds nothing to approve.
	err = s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.ApproveRoleChange(ctx, &types.MsgApproveRoleChange{Signer: s.user2, ChangeId: changeID})
		return err
	})
	require.ErrorContains(err, "pending role change not found")

	// The same role updates can be proposed again.
	require.NoError(s.runTx(func(ctx sdk.Context) error {
		_, err := msgServer.ProposeRoleChange(ctx, &types.MsgProposeRoleChange{Signer: s.user1, Key: key, RoleUpdates: roleUpdates})
		return err
	}), "new proposal must be accepted after the expired record is removed")
}

// TestPendingRoleChange_ExpiredBlocksProposal verifies that an expired pending change that has not
// been pruned yet is removed when a different change is proposed for the same NFT, instead of
// blocking it.
func (s *KeeperTestSuite) TestPendingRoleChange_ExpiredBlocksProposal() {
	require := s.Require()
	key, _, oldID := s.setupExpiringControllerChange()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)

	var newID string
	require.NoError(s.runTx(func(ctx sdk.Context) error {
		resp, err := msgServer.ProposeRoleChange(ctx, &types.MsgProposeRoleChange{
			Signer: s.user1,
			Key:    key,
			RoleUpdates: []types.RoleUpdate{
				{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user2}},
				{Role: types.RegistryRole_REGISTRY_ROLE_ORIGINATOR, Addresses: []string{s.user1}},
			},
		})
		if err == nil {
			newID = resp.ChangeId
		}
		return err
	}), "proposal must succeed after the expired pending change is removed")

	change, err := s.app.RegistryKeeper.GetPendingRoleChange(s.ctx, oldID)
	require.NoError(err)
	require.Nil(change, "expired change must be removed after the transaction")
	require.Equal([]string{newID}, s.expirationIndexIDs(), "only the new change must remain in the expiration index")
}

// TestPendingRoleChange_ExpiryBypassViaPropose verifies that proposing the same role updates as an
// expired pending change that has not been pruned yet replaces it with a new pending change.
// Approvals recorded before the expiry are discarded, so the expiry cannot be bypassed by
// co-approving through MsgProposeRoleChange.
func (s *KeeperTestSuite) TestPendingRoleChange_ExpiryBypassViaPropose() {
	require := s.Require()
	key, roleUpdates, changeID := s.setupExpiringControllerChange()
	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)

	// user1 proposes the same change again, opening a new pending change that needs every approval.
	require.NoError(s.runTx(func(ctx sdk.Context) error {
		resp, err := msgServer.ProposeRoleChange(ctx, &types.MsgProposeRoleChange{Signer: s.user1, Key: key, RoleUpdates: roleUpdates})
		if err == nil {
			require.Equal(changeID, resp.ChangeId)
			require.False(resp.Applied, "approvals from the expired change must not be used")
		}
		return err
	}))

	change, err := s.app.RegistryKeeper.GetPendingRoleChange(s.ctx, changeID)
	require.NoError(err)
	require.NotNil(change)
	require.Equal(s.user1, change.Proposer)
	require.Equal([]string{s.user1}, change.Approvals)
	require.Equal(s.ctx.BlockTime().Add(time.Hour), change.ExpiresAt, "the new pending change must have a new expiry")
	require.Equal([]string{changeID}, s.expirationIndexIDs(), "the old expiration index entry must be replaced")

	// BeginBlock must not prune the new, unexpired change.
	require.NoError(s.app.RegistryKeeper.BeginBlocker(s.ctx))
	change, err = s.app.RegistryKeeper.GetPendingRoleChange(s.ctx, changeID)
	require.NoError(err)
	require.NotNil(change, "an unexpired change must not be pruned")

	// user2 approves the new pending change, which now satisfies the policy.
	require.NoError(s.runTx(func(ctx sdk.Context) error {
		resp, err := msgServer.ApproveRoleChange(ctx, &types.MsgApproveRoleChange{Signer: s.user2, ChangeId: changeID})
		if err == nil {
			require.True(resp.Applied)
		}
		return err
	}))
	hasRole, err := s.app.RegistryKeeper.HasRole(s.ctx, key, types.RegistryRole_REGISTRY_ROLE_CONTROLLER, s.user2)
	require.NoError(err)
	require.True(hasRole)
	require.Empty(s.expirationIndexIDs(), "applying a change must remove its expiration index entry")
}

// TestPruneExpiredPendingRoleChanges verifies that pruning removes only changes whose expiry is at
// or before the block time, honors the limit, emits EventRoleChangeExpired, and keeps the expiration
// index in sync.
func (s *KeeperTestSuite) TestPruneExpiredPendingRoleChanges() {
	require := s.Require()
	k := s.app.RegistryKeeper
	now := s.ctx.BlockTime()

	newChange := func(id string, expiresAt time.Time) types.PendingRoleChange {
		return types.PendingRoleChange{
			Id:       id,
			Key:      &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: id},
			Proposer: s.user1,
			RoleUpdates: []types.RoleUpdate{
				{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user2}},
			},
			ExpiresAt: expiresAt,
		}
	}
	for _, change := range []types.PendingRoleChange{
		newChange("expired-a", now.Add(-2*time.Hour)),
		newChange("expired-b", now.Add(-time.Hour)),
		newChange("expires-now", now),
		newChange("future", now.Add(time.Nanosecond)),
		newChange("no-expiry", time.Time{}),
	} {
		require.NoError(k.SetPendingRoleChange(s.ctx, change))
	}
	require.ElementsMatch([]string{"expired-a", "expired-b", "expires-now", "future"}, s.expirationIndexIDs(),
		"only changes with an expiry are indexed")

	exists := func(id string) bool {
		change, err := k.GetPendingRoleChange(s.ctx, id)
		require.NoError(err)
		return change != nil
	}

	// A limit of 2 prunes the two earliest expirations.
	ctx := s.ctx.WithEventManager(sdk.NewEventManager())
	pruned, err := k.PruneExpiredPendingRoleChanges(ctx, 2)
	require.NoError(err)
	require.Equal(2, pruned)
	require.False(exists("expired-a"))
	require.False(exists("expired-b"))
	require.True(exists("expires-now"))
	expEvents := sdk.Events{}
	for _, id := range []string{"expired-a", "expired-b"} {
		ev, err := sdk.TypedEventToEvent(types.NewEventRoleChangeExpired(id))
		require.NoError(err)
		expEvents = append(expEvents, ev)
	}
	require.Equal(expEvents, ctx.EventManager().Events())

	// BeginBlock prunes the rest of the expired changes.
	require.NoError(k.BeginBlocker(s.ctx))
	require.False(exists("expires-now"), "a change expiring at the block time is expired")
	require.True(exists("future"))
	require.True(exists("no-expiry"))
	require.Equal([]string{"future"}, s.expirationIndexIDs())

	// Removing a change also removes its expiration index entry.
	require.NoError(k.RemovePendingRoleChange(s.ctx, "future"))
	require.Empty(s.expirationIndexIDs())
}

func (s *KeeperTestSuite) TestRegisterNFTMsgServer() {
	tests := []struct {
		name     string
		msg      *types.MsgRegisterNFT
		expErr   string
		expKey   *types.RegistryKey
		expRoles []types.RolesEntry
	}{
		{
			name: "successful registration",
			msg: &types.MsgRegisterNFT{
				Signer: s.user1Addr.String(),
				Key: &types.RegistryKey{
					AssetClassId: s.validNFTClass.Id,
					NftId:        s.validNFT.Id,
				},
				Roles: []types.RolesEntry{
					{
						Role:      types.RegistryRole_REGISTRY_ROLE_ORIGINATOR,
						Addresses: []string{s.user1Addr.String()},
					},
				},
			},
			expErr: "",
			expKey: &types.RegistryKey{
				AssetClassId: s.validNFTClass.Id,
				NftId:        s.validNFT.Id,
			},
			expRoles: []types.RolesEntry{
				{
					Role:      types.RegistryRole_REGISTRY_ROLE_ORIGINATOR,
					Addresses: []string{s.user1Addr.String()},
				},
			},
		},
		{
			name: "duplicate registration",
			msg: &types.MsgRegisterNFT{
				Signer: s.user1Addr.String(),
				Key: &types.RegistryKey{
					AssetClassId: s.validNFTClass.Id,
					NftId:        s.validNFT.Id,
				},
				Roles: []types.RolesEntry{
					{
						Role:      types.RegistryRole_REGISTRY_ROLE_ORIGINATOR,
						Addresses: []string{s.user1Addr.String()},
					},
				},
			},
			expErr: "registry already exists",
		},
		{
			name: "non-existent NFT",
			msg: &types.MsgRegisterNFT{
				Signer: s.user1Addr.String(),
				Key: &types.RegistryKey{
					AssetClassId: "nonexistent",
					NftId:        "nonexistent",
				},
				Roles: []types.RolesEntry{
					{
						Role:      types.RegistryRole_REGISTRY_ROLE_ORIGINATOR,
						Addresses: []string{s.user1Addr.String()},
					},
				},
			},
			expErr: "NFT does not exist",
		},
		{
			name: "wrong authority",
			msg: &types.MsgRegisterNFT{
				Signer: s.user2Addr.String(),
				Key: &types.RegistryKey{
					AssetClassId: s.validNFTClass.Id,
					NftId:        s.validNFT.Id,
				},
				Roles: []types.RolesEntry{
					{
						Role:      types.RegistryRole_REGISTRY_ROLE_ORIGINATOR,
						Addresses: []string{s.user1Addr.String()},
					},
				},
			},
			expErr: "unauthorized access: signer does not own the NFT: unauthorized",
		},
	}

	msgServer := keeper.NewMsgServer(s.app.RegistryKeeper)

	for _, tc := range tests {
		s.Run(tc.name, func() {
			_, err := msgServer.RegisterNFT(s.ctx, tc.msg)
			if tc.expErr != "" {
				s.Require().Error(err)
				s.Require().Contains(err.Error(), tc.expErr)
			} else {
				s.Require().NoError(err)

				// Verify registry was created
				entry, err := s.app.RegistryKeeper.GetRegistry(s.ctx, tc.expKey)
				s.Require().NoError(err)
				s.Require().NotNil(entry)
				s.Require().Equal(tc.expKey, entry.Key)
				s.Require().Equal(tc.expRoles, entry.Roles)
			}
		})
	}
}

// TestAssociateRegistryClass_ControllerCannotAssociate verifies that a CONTROLLER signer that does
// not own the NFT cannot associate a registry class on an existing entry.
func (s *KeeperTestSuite) TestAssociateRegistryClass_ControllerCannotAssociate() {
	require := s.Require()
	key := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}

	// Create a class whose asset_class_id matches the entry.
	class := types.RegistryClass{
		RegistryClassId:    "test-class",
		AssetClassId:       s.validNFTClass.Id,
		Maintainer:         s.user1,
		RoleAuthorizations: nil,
	}
	require.NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, class))

	// Register with user2 as the controller but no class yet; user1 owns the NFT.
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user2}},
	}, ""))

	msg := &types.MsgAssociateRegistryClass{
		Signer:          s.user2,
		Key:             key,
		RegistryClassId: "test-class",
	}
	_, err := keeper.NewMsgServer(s.app.RegistryKeeper).AssociateRegistryClass(s.ctx, msg)
	require.ErrorContains(err, "signer does not own the NFT", "a controller that does not own the NFT must be rejected")

	entry, err := s.app.RegistryKeeper.GetRegistry(s.ctx, key)
	require.NoError(err)
	require.NotNil(entry)
	require.Empty(entry.RegistryClassId, "registry_class_id must not be updated")
}

// TestAssociateRegistryClass_NFTOwnerCanAssociateWhenControllerSet verifies that the NFT owner can
// associate a registry class even when a separate controller is set.
func (s *KeeperTestSuite) TestAssociateRegistryClass_NFTOwnerCanAssociateWhenControllerSet() {
	require := s.Require()
	key := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}

	class := types.RegistryClass{
		RegistryClassId:    "test-class",
		AssetClassId:       s.validNFTClass.Id,
		Maintainer:         s.user1,
		RoleAuthorizations: types.ControllerRoleAuthorizations(),
	}
	require.NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, class))

	// user2 is the controller; user1 owns the NFT.
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user2}},
	}, ""))

	// user1 (NFT owner, not controller) must still be able to associate.
	msg := &types.MsgAssociateRegistryClass{
		Signer:          s.user1,
		Key:             key,
		RegistryClassId: "test-class",
	}
	_, err := keeper.NewMsgServer(s.app.RegistryKeeper).AssociateRegistryClass(s.ctx, msg)
	require.NoError(err, "NFT owner must be able to associate even when a controller is set")

	entry, err := s.app.RegistryKeeper.GetRegistry(s.ctx, key)
	require.NoError(err)
	require.Equal("test-class", entry.RegistryClassId)
}

// TestAssociateRegistryClass_UnauthorizedSignerRejected verifies that a signer who does not own the
// NFT is rejected.
func (s *KeeperTestSuite) TestAssociateRegistryClass_UnauthorizedSignerRejected() {
	require := s.Require()
	key := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}

	class := types.RegistryClass{
		RegistryClassId: "test-class",
		AssetClassId:    s.validNFTClass.Id,
		Maintainer:      s.user1,
	}
	require.NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, class))

	// user1 is the controller AND NFT owner; user2 is neither.
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{
		{Role: types.RegistryRole_REGISTRY_ROLE_CONTROLLER, Addresses: []string{s.user1}},
	}, ""))

	msg := &types.MsgAssociateRegistryClass{
		Signer:          s.user2,
		Key:             key,
		RegistryClassId: "test-class",
	}
	_, err := keeper.NewMsgServer(s.app.RegistryKeeper).AssociateRegistryClass(s.ctx, msg)
	require.Error(err, "signer who does not own the NFT must be rejected")
}

// TestAssociateRegistryClass_NFTOwnerCanAssociateWithoutController verifies that the NFT owner can
// associate a class when no controller is set on the entry.
func (s *KeeperTestSuite) TestAssociateRegistryClass_NFTOwnerCanAssociateWithoutController() {
	require := s.Require()
	key := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}

	class := types.RegistryClass{
		RegistryClassId: "test-class",
		AssetClassId:    s.validNFTClass.Id,
		Maintainer:      s.user1,
	}
	require.NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, class))

	// No controller set — entry created by user1 who also owns the NFT.
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{}, ""))

	msg := &types.MsgAssociateRegistryClass{
		Signer:          s.user1,
		Key:             key,
		RegistryClassId: "test-class",
	}
	_, err := keeper.NewMsgServer(s.app.RegistryKeeper).AssociateRegistryClass(s.ctx, msg)
	require.NoError(err, "NFT owner must be allowed when no controller is set")

	entry, err := s.app.RegistryKeeper.GetRegistry(s.ctx, key)
	require.NoError(err)
	require.Equal("test-class", entry.RegistryClassId)
}

// TestAssociateRegistryClass_ScopeDataOwnerCanAssociate verifies that a scope data-owner party can
// associate a registry class when the NFT is a Provenance Metadata Scope.
func (s *KeeperTestSuite) TestAssociateRegistryClass_ScopeDataOwnerCanAssociate() {
	require := s.Require()

	// Create a real Provenance Metadata Scope.
	scopeID := metadatatypes.ScopeMetadataAddress(uuid.New())
	specID := metadatatypes.ScopeSpecMetadataAddress(uuid.New())
	scope := metadatatypes.NewScope(
		scopeID,
		specID,
		[]metadatatypes.Party{
			{Address: s.user1, Role: metadatatypes.PartyType_PARTY_TYPE_OWNER},
		},
		nil,   // no data access
		"",    // no value owner
		false, // no party rollup
	)
	require.NoError(s.app.MetadataKeeper.SetScope(s.ctx, *scope))

	// A scope's asset class id is its scope specification id.
	assetClassID := specID.String()
	key := &types.RegistryKey{AssetClassId: assetClassID, NftId: scopeID.String()}

	class := types.RegistryClass{
		RegistryClassId: "scope-class",
		AssetClassId:    assetClassID,
		Maintainer:      s.user1,
	}
	require.NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, class))

	// Register without controller — no scope spec check needed for this path.
	require.NoError(s.app.RegistryKeeper.SetRegistry(s.ctx, types.RegistryEntry{
		Key:             key,
		Roles:           []types.RolesEntry{},
		RegistryClassId: "",
	}))

	msg := &types.MsgAssociateRegistryClass{
		Signer:          s.user1, // user1 is a scope Owner party (data owner)
		Key:             key,
		RegistryClassId: "scope-class",
	}
	_, err := keeper.NewMsgServer(s.app.RegistryKeeper).AssociateRegistryClass(s.ctx, msg)
	require.NoError(err, "scope data owner must be allowed to associate a registry class")
}

// TestAssociateRegistryClass_OptionalScopePartyRejected verifies that an optional scope party is
// rejected, even though they appear in scope.Owners.
func (s *KeeperTestSuite) TestAssociateRegistryClass_OptionalScopePartyRejected() {
	require := s.Require()

	scopeID := metadatatypes.ScopeMetadataAddress(uuid.New())
	specID := metadatatypes.ScopeSpecMetadataAddress(uuid.New())
	scope := metadatatypes.NewScope(
		scopeID,
		specID,
		[]metadatatypes.Party{
			// user1 is an optional party — not a required data owner.
			{Address: s.user1, Role: metadatatypes.PartyType_PARTY_TYPE_OWNER, Optional: true},
		},
		nil, "", true,
	)
	require.NoError(s.app.MetadataKeeper.SetScope(s.ctx, *scope))

	assetClassID := specID.String()
	key := &types.RegistryKey{AssetClassId: assetClassID, NftId: scopeID.String()}

	class := types.RegistryClass{
		RegistryClassId: "scope-class",
		AssetClassId:    assetClassID,
		Maintainer:      s.user1,
	}
	require.NoError(s.app.RegistryKeeper.CreateRegistryClass(s.ctx, class))
	require.NoError(s.app.RegistryKeeper.SetRegistry(s.ctx, types.RegistryEntry{
		Key: key, Roles: []types.RolesEntry{},
	}))

	msg := &types.MsgAssociateRegistryClass{
		Signer:          s.user1,
		Key:             key,
		RegistryClassId: "scope-class",
	}
	_, err := keeper.NewMsgServer(s.app.RegistryKeeper).AssociateRegistryClass(s.ctx, msg)
	require.ErrorContains(err, "required data owner", "optional scope party must be rejected")
}

// TestAssociateRegistryClass_EmptyClassIdRejected verifies that an empty registry_class_id is
// rejected at ValidateBasic.
func (s *KeeperTestSuite) TestAssociateRegistryClass_EmptyClassIdRejected() {
	require := s.Require()
	key := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}
	require.NoError(s.app.RegistryKeeper.CreateRegistry(s.ctx, key, []types.RolesEntry{}, ""))

	msg := types.MsgAssociateRegistryClass{
		Signer:          s.user1,
		Key:             key,
		RegistryClassId: "",
	}
	err := msg.ValidateBasic()
	require.Error(err, "empty registry_class_id must be rejected by ValidateBasic")
	require.Contains(err.Error(), "registry_class_id")
}

// TestAssociateRegistryClass_EntryNotFound verifies that the handler returns an error when there
// is no existing registry entry for the given key.
func (s *KeeperTestSuite) TestAssociateRegistryClass_EntryNotFound() {
	require := s.Require()
	key := &types.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: "non-existent-nft"}

	msg := &types.MsgAssociateRegistryClass{
		Signer:          s.user1,
		Key:             key,
		RegistryClassId: "some-class",
	}
	_, err := keeper.NewMsgServer(s.app.RegistryKeeper).AssociateRegistryClass(s.ctx, msg)
	require.Error(err, "must return an error when the registry entry does not exist")
}
