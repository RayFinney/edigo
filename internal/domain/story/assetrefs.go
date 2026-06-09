package story

import (
	"fmt"

	"github.com/sunzinet/edigo/internal/domain/contenttype"
)

// AssetRef is an asset UUID found at a JSON path in a content tree.
type AssetRef struct {
	Path string
	ID   string
}

// CollectAssetRefs walks asset fields (schema-driven, including nested
// bloks) and returns every non-empty reference with its path. Asset fields
// are non-translatable by schema rule, so no __i18n__ variants can hide
// references from collection (A17).
func CollectAssetRefs(schema contenttype.Schema, resolve Resolver, content map[string]any) ([]AssetRef, error) {
	return collectAssetRefs(schema, resolve, content, "", 0)
}

func collectAssetRefs(schema contenttype.Schema, resolve Resolver, content map[string]any, path string, depth int) ([]AssetRef, error) {
	if depth > MaxContentDepth {
		return nil, nil
	}
	var out []AssetRef
	for _, f := range schema {
		switch f.Type {
		case contenttype.FieldAsset:
			if id, ok := content[f.Name].(string); ok && id != "" {
				out = append(out, AssetRef{Path: joinPath(path, f.Name), ID: id})
			}
		case contenttype.FieldBloks:
			arr, ok := content[f.Name].([]any)
			if !ok {
				continue
			}
			for i, el := range arr {
				m, ok := el.(map[string]any)
				if !ok {
					continue
				}
				comp, _ := m["component"].(string)
				if comp == "" {
					continue
				}
				subSchema, found, err := resolve(comp)
				if err != nil {
					return nil, err
				}
				if !found {
					continue
				}
				refs, err := collectAssetRefs(subSchema, resolve, m, fmt.Sprintf("%s.%d", joinPath(path, f.Name), i), depth+1)
				if err != nil {
					return nil, err
				}
				out = append(out, refs...)
			}
		}
	}
	return out, nil
}
