package story

import (
	"context"
	"testing"

	"github.com/sunzinet/edigo/internal/domain"
)

const (
	assetOK      = "0197a3a3-1111-7111-8111-aaaaaaaaaaaa"
	assetMissing = "0197a3a3-2222-7222-8222-bbbbbbbbbbbb"
)

func TestAssetRefValidation(t *testing.T) {
	svc, _, _, assets := newTestServiceWithAssets()
	assets.missing[assetMissing] = true

	// valid ref (top level and nested) passes
	if _, err := svc.Create(context.Background(), CreateCmd{
		SpaceID: "sp", Name: "S", Slug: "s", ContentTypeID: ptr("ct-page"),
		Content: map[string]any{
			"title": "x", "image": assetOK,
			"body": []any{map[string]any{"component": "hero", "background": assetOK}},
		},
	}); err != nil {
		t.Fatalf("valid refs must pass: %v", err)
	}

	// unknown ref at top level → 422 with path + undifferentiated message
	_, err := svc.Create(context.Background(), CreateCmd{
		SpaceID: "sp", Name: "S2", Slug: "s2", ContentTypeID: ptr("ct-page"),
		Content: map[string]any{"title": "x", "image": assetMissing},
	})
	v, ok := domain.AsValidation(err)
	if !ok {
		t.Fatalf("expected validation error, got %v", err)
	}
	if v.Details["image"] != "unknown asset" {
		t.Fatalf("details: %v", v.Details)
	}

	// unknown ref nested in a blok → path includes the blok index
	_, err = svc.Create(context.Background(), CreateCmd{
		SpaceID: "sp", Name: "S3", Slug: "s3", ContentTypeID: ptr("ct-page"),
		Content: map[string]any{
			"title": "x",
			"body":  []any{map[string]any{"component": "hero", "background": assetMissing}},
		},
	})
	v, ok = domain.AsValidation(err)
	if !ok {
		t.Fatalf("expected validation error, got %v", err)
	}
	if v.Details["body.0.background"] != "unknown asset" {
		t.Fatalf("details: %v", v.Details)
	}

	// non-UUID asset value is rejected at the schema layer (never hits ExistAll)
	_, err = svc.Create(context.Background(), CreateCmd{
		SpaceID: "sp", Name: "S4", Slug: "s4", ContentTypeID: ptr("ct-page"),
		Content: map[string]any{"title": "x", "image": "not-a-uuid"},
	})
	v, ok = domain.AsValidation(err)
	if !ok {
		t.Fatalf("expected validation error, got %v", err)
	}
	if _, found := v.Details["image"]; !found {
		t.Fatalf("details: %v", v.Details)
	}
}
