package keeper

import (
	"context"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/provenance-io/provenance/x/registry/types"
)

// MaxExpiredPendingRoleChangesPerBlock is the maximum number of expired pending role changes pruned
// in a single BeginBlock. Any remaining expired changes are pruned in later blocks.
//
// BeginBlock is not gas-metered, so this cap is the only limit on the work. Pruning takes about 6µs
// per change against an in-memory store, so a full batch leaves a wide margin under the block
// interval even if disk reads make it much slower on a node.
const MaxExpiredPendingRoleChangesPerBlock = 1_000

// BeginBlocker prunes expired pending role changes.
func (k Keeper) BeginBlocker(ctx context.Context) error {
	sdkCtx := sdk.UnwrapSDKContext(ctx)
	cacheCtx, writeCache := sdkCtx.CacheContext()
	pruned, err := k.PruneExpiredPendingRoleChanges(cacheCtx, MaxExpiredPendingRoleChangesPerBlock)
	if err != nil {
		/*
		 * Failing to prune is not worth halting the chain over. The cached changes are discarded so
		 * state stays consistent, expired changes still cannot be approved, and pruning is retried
		 * in the next block.
		 */
		sdkCtx.Logger().Error("failed to prune expired pending role changes",
			"module", types.ModuleName, "error", err)
		return nil
	}
	writeCache()
	if pruned > 0 {
		sdkCtx.Logger().Debug("pruned expired pending role changes",
			"module", types.ModuleName, "count", pruned)
	}
	return nil
}
