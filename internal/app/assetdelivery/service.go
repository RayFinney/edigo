// Package assetdelivery implements the public read side for asset
// binaries. There is no auth here by design (public-by-UUID model);
// space scoping is irrelevant because lookups are by unguessable id.
package assetdelivery

import (
	"context"
	"io"

	"github.com/sunzinet/edigo/internal/app"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/asset"
)

// Repo is the single delivery lookup (postgres.AssetRepo.GetForDelivery):
// raw and transformed paths share it, so soft-delete filtering can never
// diverge (A15).
type Repo interface {
	GetForDelivery(ctx context.Context, id string) (asset.Asset, error)
}

type Service struct {
	repo  Repo
	blob  app.BlobStore
	proxy ImageProxy // nil when imgproxy is not configured (transforms → 501)
}

func NewService(repo Repo, blob app.BlobStore, proxy ImageProxy) *Service {
	return &Service{repo: repo, blob: blob, proxy: proxy}
}

// resolve returns the asset when id and filename match a live row; every
// failure mode is ErrNotFound (no existence oracle, A16).
func (s *Service) resolve(ctx context.Context, assetID, filename string) (asset.Asset, error) {
	a, err := s.repo.GetForDelivery(ctx, assetID)
	if err != nil {
		return asset.Asset{}, err
	}
	if a.Filename != filename {
		return asset.Asset{}, domain.ErrNotFound
	}
	return a, nil
}

// Open streams the raw binary.
func (s *Service) Open(ctx context.Context, assetID, filename string) (io.ReadCloser, asset.Asset, error) {
	a, err := s.resolve(ctx, assetID, filename)
	if err != nil {
		return nil, asset.Asset{}, err
	}
	r, _, err := s.blob.Get(ctx, asset.StorageKey(a.SpaceID, a.ID, a.Filename))
	if err != nil {
		return nil, asset.Asset{}, err
	}
	return r, a, nil
}
