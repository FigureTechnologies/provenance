package keeper

import (
	"context"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/provenance-io/provenance/x/registry/types"
)

// policyCacheKey is the context key for a policyCache.
type policyCacheKey struct{}

// policyCache holds the registry classes and params read while handling a single message. Authorizing
// one role change resolves the same policies several times, and a batch does so for every item, so
// without this most of the gas in a batch would go to reading the same registry class again.
//
// It must only be used by handlers that do not change registry classes or params.
type policyCache struct {
	classes map[string]*types.RegistryClass
	params  *types.Params
}

// withPolicyCache returns a context that remembers the policies read with it. If ctx already has a
// policy cache, it is returned unchanged, so the items of a batch share the batch's cache.
func withPolicyCache(ctx context.Context) context.Context {
	if getPolicyCache(ctx) != nil {
		return ctx
	}
	cache := &policyCache{classes: make(map[string]*types.RegistryClass)}
	return sdk.UnwrapSDKContext(ctx).WithValue(policyCacheKey{}, cache)
}

// getPolicyCache returns the policy cache in ctx, or nil if it doesn't have one.
func getPolicyCache(ctx context.Context) *policyCache {
	cache, _ := ctx.Value(policyCacheKey{}).(*policyCache)
	return cache
}

// policyClass is like GetRegistryClass, but uses the policy cache in ctx if there is one. The returned
// class may be shared, so it must not be modified.
func (k Keeper) policyClass(ctx context.Context, registryClassID string) (*types.RegistryClass, error) {
	cache := getPolicyCache(ctx)
	if cache == nil {
		return k.GetRegistryClass(ctx, registryClassID)
	}
	if class, ok := cache.classes[registryClassID]; ok {
		return class, nil
	}
	class, err := k.GetRegistryClass(ctx, registryClassID)
	if err != nil {
		return nil, err
	}
	cache.classes[registryClassID] = class
	return class, nil
}

// policyParams is like GetParams, but uses the policy cache in ctx if there is one. The returned params
// may be shared, so they must not be modified.
func (k Keeper) policyParams(ctx context.Context) types.Params {
	cache := getPolicyCache(ctx)
	if cache == nil {
		return k.GetParams(ctx)
	}
	if cache.params == nil {
		params := k.GetParams(ctx)
		cache.params = &params
	}
	return *cache.params
}
