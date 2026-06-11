package delivery

import (
	"context"
	"regexp"

	"github.com/sunzinet/edigo/internal/domain/asset"
	"github.com/sunzinet/edigo/internal/domain/contenttype"
	"github.com/sunzinet/edigo/internal/domain/story"
)

// Only UUID-shaped values participate in resolution. Anything else in an
// asset field (e.g. legacy URL strings from before a field's type changed)
// passes through delivery unchanged — it must never reach the uuid-typed
// lookup, and blanking it would break content that still renders fine.
var uuidRE = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Asset-field resolution: stored content carries the asset's UUID; consuming
// frontends need a URL (and alt text). Delivery replaces every asset-type
// field value with a small ref object — schema-driven, so the walk only
// touches fields a content type declares as `asset`:
//
//	{"id": "…", "filename": "…", "url": "/cdn/v1/assets/<id>/<file>", "alt": "…"}
//
// Missing or soft-deleted assets resolve to null (the UUID never leaks).

type ContentTypes interface {
	List(ctx context.Context, spaceID string) ([]contenttype.ContentType, error)
}

type AssetLookup interface {
	// GetMany returns the live (non-deleted) assets among ids, keyed by id.
	GetMany(ctx context.Context, spaceID string, ids []string) (map[string]asset.Asset, error)
}

// resolveAssets rewrites asset fields across the given stories in place
// (their content trees are already private copies from ResolveLanguage).
func (s *Service) resolveAssets(ctx context.Context, spaceID, language, defaultLang string, stories []*Story) error {
	types, err := s.types.List(ctx, spaceID)
	if err != nil {
		return err
	}
	schemas := make(map[string]contenttype.Schema, len(types))
	for _, ct := range types {
		schemas[ct.Slug] = ct.Schema
	}

	ids := map[string]struct{}{}
	for _, st := range stories {
		collectAssetIDs(st.Content, schemas[st.ContentTypeSlug], schemas, 0, ids)
	}
	if len(ids) == 0 {
		return nil
	}
	list := make([]string, 0, len(ids))
	for id := range ids {
		list = append(list, id)
	}
	assets, err := s.assets.GetMany(ctx, spaceID, list)
	if err != nil {
		return err
	}

	for _, st := range stories {
		st.Content = substituteAssets(st.Content, schemas[st.ContentTypeSlug], schemas, assets, language, defaultLang, 0)
	}
	return nil
}

func collectAssetIDs(content map[string]any, schema contenttype.Schema, schemas map[string]contenttype.Schema, depth int, out map[string]struct{}) {
	if content == nil || schema == nil || depth > story.MaxContentDepth {
		return
	}
	for _, f := range schema {
		switch f.Type {
		case contenttype.FieldAsset:
			if id, ok := content[f.Name].(string); ok && uuidRE.MatchString(id) {
				out[id] = struct{}{}
			}
		case contenttype.FieldBloks:
			items, _ := content[f.Name].([]any)
			for _, item := range items {
				blok, ok := item.(map[string]any)
				if !ok {
					continue
				}
				slug, _ := blok["component"].(string)
				collectAssetIDs(blok, schemas[slug], schemas, depth+1, out)
			}
		}
	}
}

func substituteAssets(content map[string]any, schema contenttype.Schema, schemas map[string]contenttype.Schema, assets map[string]asset.Asset, language, defaultLang string, depth int) map[string]any {
	if content == nil || schema == nil || depth > story.MaxContentDepth {
		return content
	}
	for _, f := range schema {
		switch f.Type {
		case contenttype.FieldAsset:
			id, ok := content[f.Name].(string)
			if !ok || !uuidRE.MatchString(id) {
				continue
			}
			if a, found := assets[id]; found {
				content[f.Name] = map[string]any{
					"id":       a.ID,
					"filename": a.Filename,
					"url":      "/cdn/v1/assets/" + a.ID + "/" + a.Filename,
					"alt":      altFor(a, language, defaultLang),
				}
			} else {
				content[f.Name] = nil
			}
		case contenttype.FieldBloks:
			items, _ := content[f.Name].([]any)
			for _, item := range items {
				blok, ok := item.(map[string]any)
				if !ok {
					continue
				}
				slug, _ := blok["component"].(string)
				substituteAssets(blok, schemas[slug], schemas, assets, language, defaultLang, depth+1)
			}
		}
	}
	return content
}

func altFor(a asset.Asset, language, defaultLang string) string {
	if alt, ok := a.Alt[language]; ok && alt != "" {
		return alt
	}
	return a.Alt[defaultLang]
}
