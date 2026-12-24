package keeper_test

import (
	"strings"

	"github.com/google/uuid"

	ledger "github.com/provenance-io/provenance/x/ledger/types"
	metadatatypes "github.com/provenance-io/provenance/x/metadata/types"
	registrykeeper "github.com/provenance-io/provenance/x/registry/keeper"
	registrytypes "github.com/provenance-io/provenance/x/registry/types"
)

// TestRequireAuthorization_NoRegistry_Owner verifies owner is authorized when no registry exists.
func (s *TestSuite) TestRequireAuthorization_NoRegistry_Owner() {
	rk := &registrytypes.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}
	err := s.keeper.RequireAuthorization(s.ctx, s.addr1.String(), rk)
	s.Require().NoError(err)
}

// TestRequireAuthorization_NoRegistry_NonOwner verifies non-owner is unauthorized when no registry exists.
func (s *TestSuite) TestRequireAuthorization_NoRegistry_NonOwner() {
	rk := &registrytypes.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}
	err := s.keeper.RequireAuthorization(s.ctx, s.addr2.String(), rk)
	s.Require().ErrorIs(err, ledger.ErrUnauthorized)
}

// TestRequireAuthorization_WithServicer verifies servicer is authorized and owner is denied when a servicer role exists.
func (s *TestSuite) TestRequireAuthorization_WithServicer() {
	rk := &registrytypes.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}
	roles := []registrytypes.RolesEntry{{Role: registrytypes.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{s.addr2.String()}}}
	s.Require().NoError(s.registryKeeper.CreateRegistry(s.ctx, rk, roles, ""))

	// Servicer allowed
	err := s.keeper.RequireAuthorization(s.ctx, s.addr2.String(), rk)
	s.Require().NoError(err)

	// Owner explicitly denied when servicer exists
	err = s.keeper.RequireAuthorization(s.ctx, s.addr1.String(), rk)
	s.Require().ErrorIs(err, ledger.ErrUnauthorized)
}

// TestRequireAuthorization_EmptyServicerAddresses falls back to owner auth when servicer role has no addresses.
func (s *TestSuite) TestRequireAuthorization_EmptyServicerAddresses() {
	rk := &registrytypes.RegistryKey{AssetClassId: s.validNFTClass.Id, NftId: s.validNFT.Id}
	roles := []registrytypes.RolesEntry{{Role: registrytypes.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{}}}
	s.Require().NoError(s.registryKeeper.CreateRegistry(s.ctx, rk, roles, ""))

	// Owner allowed
	err := s.keeper.RequireAuthorization(s.ctx, s.addr1.String(), rk)
	s.Require().NoError(err)

	// Non-owner denied
	err = s.keeper.RequireAuthorization(s.ctx, s.addr3.String(), rk)
	s.Require().ErrorIs(err, ledger.ErrUnauthorized)
}

// TestRequireAuthorization_ScopeServicerAnyKey verifies that a scope's owner cannot get around the
// scope's servicer by using a key other than the one the scope is registered under.
func (s *TestSuite) TestRequireAuthorization_ScopeServicerAnyKey() {
	scopeID := metadatatypes.ScopeMetadataAddress(uuid.New())
	specID := metadatatypes.ScopeSpecMetadataAddress(uuid.New())
	scope := metadatatypes.NewScope(scopeID, specID,
		[]metadatatypes.Party{{Address: s.addr1.String(), Role: metadatatypes.PartyType_PARTY_TYPE_OWNER}}, nil, s.addr1.String(), false)
	s.Require().NoError(s.app.MetadataKeeper.SetScope(s.ctx, *scope))

	keys := map[string]*registrytypes.RegistryKey{
		"registered key":        {AssetClassId: specID.String(), NftId: scopeID.String()},
		"uppercase scope":       {AssetClassId: specID.String(), NftId: strings.ToUpper(scopeID.String())},
		"different asset class": {AssetClassId: metadatatypes.ScopeSpecMetadataAddress(uuid.New()).String(), NftId: scopeID.String()},
	}
	for name, key := range keys {
		s.Require().NoError(s.keeper.RequireAuthorization(s.ctx, s.addr1.String(), key), "owner without a servicer: %s", name)
	}

	roles := []registrytypes.RolesEntry{{Role: registrytypes.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{s.addr2.String()}}}
	s.Require().NoError(s.registryKeeper.CreateRegistry(s.ctx, keys["registered key"], roles, ""))
	for name, key := range keys {
		s.Require().ErrorIs(s.keeper.RequireAuthorization(s.ctx, s.addr1.String(), key), ledger.ErrUnauthorized, "owner: %s", name)
		s.Require().NoError(s.keeper.RequireAuthorization(s.ctx, s.addr2.String(), key), "servicer: %s", name)
	}
}

// TestRequireAuthorization_ScopeDuplicateEntry verifies that a leftover duplicate entry for a scope can't
// be used to get around the servicer in the entry that governs the scope.
func (s *TestSuite) TestRequireAuthorization_ScopeDuplicateEntry() {
	scopeID := metadatatypes.ScopeMetadataAddress(uuid.New())
	specID := metadatatypes.ScopeSpecMetadataAddress(uuid.New())
	scope := metadatatypes.NewScope(scopeID, specID,
		[]metadatatypes.Party{{Address: s.addr1.String(), Role: metadatatypes.PartyType_PARTY_TYPE_OWNER}}, nil, s.addr1.String(), false)
	s.Require().NoError(s.app.MetadataKeeper.SetScope(s.ctx, *scope))

	current := &registrytypes.RegistryKey{AssetClassId: specID.String(), NftId: scopeID.String()}
	stale := &registrytypes.RegistryKey{AssetClassId: "another-asset-class", NftId: scopeID.String()}
	servicer := []registrytypes.RolesEntry{{Role: registrytypes.RegistryRole_REGISTRY_ROLE_SERVICER, Addresses: []string{s.addr2.String()}}}
	s.Require().NoError(s.registryKeeper.SetRegistry(s.ctx, registrytypes.RegistryEntry{Key: current, Roles: servicer}))
	s.Require().NoError(s.registryKeeper.SetRegistry(s.ctx, registrytypes.RegistryEntry{Key: stale}))
	s.Require().NoError(registrykeeper.NewMigrator(s.registryKeeper).Migrate1to2(s.ctx))

	for _, key := range []*registrytypes.RegistryKey{current, stale} {
		s.Require().ErrorIs(s.keeper.RequireAuthorization(s.ctx, s.addr1.String(), key), ledger.ErrUnauthorized, "owner: %s", key)
		s.Require().NoError(s.keeper.RequireAuthorization(s.ctx, s.addr2.String(), key), "servicer: %s", key)
	}
}
