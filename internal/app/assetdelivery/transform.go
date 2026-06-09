package assetdelivery

import (
	"context"
	"io"
	"net/url"
	"strconv"

	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/asset"
)

const maxDimension = 4000

// Transform is a validated set of image-optimization parameters.
type Transform struct {
	Width   int    // 0 = auto
	Height  int    // 0 = auto
	Fit     string // cover | contain | fill (validated; adapter maps to engine terms)
	Quality int    // 0 = engine default
	Format  string // webp | avif | jpeg | png | "" (= auto-negotiate)
}

// ImageResult is the proxied engine response (allowlisted fields only — A11).
type ImageResult struct {
	ContentType   string
	ContentLength int64
	Body          io.ReadCloser
}

// ImageProxy is the engine port (imgproxy adapter). acceptWebP/acceptAVIF
// carry the normalized client Accept for auto-format negotiation.
type ImageProxy interface {
	Fetch(ctx context.Context, storageKey string, tr Transform, acceptWebP, acceptAVIF bool) (ImageResult, error)
}

var allowedParams = map[string]bool{"w": true, "h": true, "fit": true, "q": true, "format": true}

// ParseTransform validates query params strictly: unknown keys are 422
// (allowlist, never ignore — A8/A18).
func ParseTransform(params url.Values) (Transform, error) {
	tr := Transform{Fit: "cover"}
	for key := range params {
		if !allowedParams[key] {
			return Transform{}, domain.NewValidation(key, "unknown transform parameter")
		}
	}
	var err error
	if tr.Width, err = boundedInt(params, "w", 1, maxDimension); err != nil {
		return Transform{}, err
	}
	if tr.Height, err = boundedInt(params, "h", 1, maxDimension); err != nil {
		return Transform{}, err
	}
	if tr.Quality, err = boundedInt(params, "q", 1, 100); err != nil {
		return Transform{}, err
	}
	if fit := params.Get("fit"); fit != "" {
		switch fit {
		case "cover", "contain", "fill":
			tr.Fit = fit
		default:
			return Transform{}, domain.NewValidation("fit", "must be cover, contain or fill")
		}
	}
	switch format := params.Get("format"); format {
	case "", "auto":
		tr.Format = ""
	case "webp", "avif", "jpeg", "png":
		tr.Format = format
	default:
		return Transform{}, domain.NewValidation("format", "must be webp, avif, jpeg, png or auto")
	}
	return tr, nil
}

func boundedInt(params url.Values, name string, min, max int) (int, error) {
	raw := params.Get(name)
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < min || n > max {
		return 0, domain.Validationf(name, "must be an integer between %d and %d", min, max)
	}
	return n, nil
}

// OpenTransformed serves an optimized image variant via the engine. It
// reuses the exact raw-delivery lookup (deleted → 404 before any upstream
// contact, A15).
func (s *Service) OpenTransformed(ctx context.Context, assetID, filename string, tr Transform, acceptWebP, acceptAVIF bool) (ImageResult, asset.Asset, error) {
	a, err := s.resolve(ctx, assetID, filename)
	if err != nil {
		return ImageResult{}, asset.Asset{}, err
	}
	if !asset.Transformable(a.ContentType) {
		return ImageResult{}, asset.Asset{}, domain.NewValidation("format", "transforms are only available for raster images")
	}
	if s.proxy == nil {
		return ImageResult{}, asset.Asset{}, domain.ErrNotImplemented
	}
	res, err := s.proxy.Fetch(ctx, asset.StorageKey(a.SpaceID, a.ID, a.Filename), tr, acceptWebP, acceptAVIF)
	if err != nil {
		return ImageResult{}, asset.Asset{}, err
	}
	return res, a, nil
}
