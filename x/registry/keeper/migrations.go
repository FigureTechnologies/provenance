package keeper

import (
	sdk "github.com/cosmos/cosmos-sdk/types"
)

// Migrator handles in-place store migrations for the registry module.
type Migrator struct {
	keeper Keeper
}

// NewMigrator returns a new Migrator.
func NewMigrator(keeper Keeper) Migrator {
	return Migrator{keeper: keeper}
}

// Migrate1to2 indexes the existing registry entries for Provenance Metadata Scopes by scope id.
func (m Migrator) Migrate1to2(ctx sdk.Context) error {
	return m.keeper.rebuildScopeEntries(ctx)
}
