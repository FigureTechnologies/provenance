package keeper

import (
	"context"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/provenance-io/provenance/x/registry/types"
)

// HasNFT checks if an NFT exists in either the metadata or nft module.
// If the assetClassId is a metadata scope, it will check if the scope exists.
// Otherwise, it will check if the NFT exists in the nft module.
func (k Keeper) HasNFT(ctx context.Context, assetClassID, nftID *string) bool {
	metadataAddress, isMetadataScope := types.MetadataScopeID(*nftID)
	if isMetadataScope {
		sdkCtx := sdk.UnwrapSDKContext(ctx)
		_, found := k.MetadataKeeper.GetScope(sdkCtx, metadataAddress)
		return found
	}
	return k.NFTKeeper.HasNFT(ctx, *assetClassID, *nftID)
}

// ValidateNFTExists returns nil if the described NFT exists, or an error otherwise.
func (k Keeper) ValidateNFTExists(ctx context.Context, assetClassID, nftID *string) error {
	hasNFT := k.HasNFT(ctx, assetClassID, nftID)
	if !hasNFT {
		return types.NewErrCodeNFTNotFound(*nftID)
	}
	return nil
}

// validateScopeAssetClass returns an error if the key's NFT is a Provenance Metadata Scope and the
// key's asset class id is not that scope's specification id, or either id is not in its canonical
// (lowercase) form. Keys for other NFTs are not checked.
//
// The registry stores entries by asset class id and NFT id, but scope lookups only use the NFT id.
// Without this check, a scope's value owner could register the same scope again under any other
// asset class id and assign roles there that the registry class governing the scope never approved.
// The ids are compared as text because entries are stored by their text, and bech32 also allows an
// id to be written in uppercase.
func (k Keeper) validateScopeAssetClass(ctx context.Context, key *types.RegistryKey) error {
	scopeAddr, isScope := types.MetadataScopeID(key.NftId)
	if !isScope {
		return nil
	}
	scope, found := k.MetadataKeeper.GetScope(sdk.UnwrapSDKContext(ctx), scopeAddr)
	if !found {
		return types.NewErrCodeNFTNotFound(key.NftId)
	}
	if key.NftId != scopeAddr.String() {
		return types.NewErrCodeInvalidField("nft_id", "%q must be the canonical scope id %q", key.NftId, scopeAddr.String())
	}
	if scope.SpecificationId.Empty() || key.AssetClassId != scope.SpecificationId.String() {
		return types.NewErrCodeScopeAssetClassMismatch(key.NftId, scope.SpecificationId.String(), key.AssetClassId)
	}
	return nil
}

// AssetClassExists checks if an asset class exists in either the metadata or nft module.
func (k Keeper) AssetClassExists(ctx context.Context, assetClassID *string) bool {
	metadataAddress, isMetadataScope := types.MetadataScopeSpecID(*assetClassID)
	if isMetadataScope {
		sdkCtx := sdk.UnwrapSDKContext(ctx)
		_, found := k.MetadataKeeper.GetScopeSpecification(sdkCtx, metadataAddress)
		return found
	}
	return k.NFTKeeper.HasClass(ctx, *assetClassID)
}

// GetNFTOwner returns the owner of an NFT.
// If the assetClassId is a metadata scope, it will return the owner of the scope.
// Otherwise, it will return the owner of the NFT from the nft module.
func (k Keeper) GetNFTOwner(ctx context.Context, assetClassID, nftID *string) sdk.AccAddress {
	metadataAddress, isMetadataScope := types.MetadataScopeID(*nftID)
	if isMetadataScope {
		sdkCtx := sdk.UnwrapSDKContext(ctx)

		// Use the value owner address as the owner of the scope.
		accAddr, err := k.MetadataKeeper.GetScopeValueOwner(sdkCtx, metadataAddress)
		if err != nil {
			return nil
		}
		return accAddr
	}
	return k.NFTKeeper.GetOwner(ctx, *assetClassID, *nftID)
}

// validateNFTOwnerOrScopeDataOwner returns nil if signer may register the NFT, or associate a registry
// class with an entry that has none. For a Provenance Metadata Scope, the signer must be the scope's
// value owner or one of its required (non-optional) data owners, whatever their party role. For all
// other NFTs, the signer must own the NFT.
func (k Keeper) validateNFTOwnerOrScopeDataOwner(ctx context.Context, assetClassID, nftID *string, signer string) error {
	metadataAddress, isMetadataScope := types.MetadataScopeID(*nftID)
	if !isMetadataScope {
		return k.ValidateNFTOwner(ctx, assetClassID, nftID, signer)
	}

	scope, found := k.MetadataKeeper.GetScope(sdk.UnwrapSDKContext(ctx), metadataAddress)
	if !found {
		return types.NewErrCodeNFTNotFound(*nftID)
	}
	for _, party := range scope.Owners {
		if !party.Optional && party.Address == signer {
			return nil
		}
	}
	if valueOwner := k.GetNFTOwner(ctx, assetClassID, nftID); len(valueOwner) > 0 && valueOwner.String() == signer {
		return nil
	}
	return types.NewErrCodeUnauthorized("signer is neither the value owner nor a required data owner of the scope")
}

// Returns an error if owned by someone else, or if the NFT doesn't exist.
func (k Keeper) ValidateNFTOwner(ctx context.Context, assetClassID, nftID *string, expOwner string) error {
	nftOwner := k.GetNFTOwner(ctx, assetClassID, nftID)
	if len(nftOwner) == 0 || nftOwner.String() != expOwner {
		return types.NewErrCodeUnauthorized("signer does not own the NFT")
	}
	return nil
}
