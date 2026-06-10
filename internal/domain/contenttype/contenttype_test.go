package contenttype

import (
	"fmt"
	"testing"

	"github.com/sunzinet/edigo/internal/domain"
)

func validCT() ContentType {
	return ContentType{
		ID: "id", SpaceID: "sp", Name: "Page", Slug: "page", Kind: KindRoot,
		Schema: Schema{
			{Name: "title", Type: FieldText, Required: true, Translatable: true},
			{Name: "body", Type: FieldBloks, BlokWhitelist: []string{"hero"}},
		},
	}
}

func TestContentTypeValidate(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*ContentType)
		wantKey string
	}{
		{"valid", func(ct *ContentType) {}, ""},
		{"valid nestable", func(ct *ContentType) { ct.Kind = KindNestable }, ""},
		{"empty name", func(ct *ContentType) { ct.Name = "" }, "name"},
		{"bad slug", func(ct *ContentType) { ct.Slug = "Page!" }, "slug"},
		{"bad kind", func(ct *ContentType) { ct.Kind = "widget" }, "kind"},

		{"field name uppercase", func(ct *ContentType) { ct.Schema[0].Name = "Title" }, "schema.0.name"},
		{"field name leading underscore", func(ct *ContentType) { ct.Schema[0].Name = "_uid" }, "schema.0.name"},
		{"field name reserved component", func(ct *ContentType) { ct.Schema[0].Name = "component" }, "schema.0.name"},
		{"field name contains i18n marker", func(ct *ContentType) { ct.Schema[0].Name = "title__i18n__de" }, "schema.0.name"},
		{"field name reserved constructor", func(ct *ContentType) { ct.Schema[0].Name = "constructor" }, "schema.0.name"},
		{"field name reserved prototype", func(ct *ContentType) { ct.Schema[0].Name = "prototype" }, "schema.0.name"},
		{"schema too large", func(ct *ContentType) {
			for i := 0; i < 101; i++ {
				ct.Schema = append(ct.Schema, Field{Name: fmt.Sprintf("f%d", i), Type: FieldText})
			}
		}, "schema"},
		{"duplicate field name", func(ct *ContentType) {
			ct.Schema[1].Name = "title"
			ct.Schema[1].BlokWhitelist = nil
			ct.Schema[1].Type = FieldText
		}, "schema.1.name"},
		{"unknown field type", func(ct *ContentType) { ct.Schema[0].Type = "markdown" }, "schema.0.type"},

		{"option without options", func(ct *ContentType) { ct.Schema[0].Type = FieldOption; ct.Schema[0].Translatable = false }, "schema.0.options"},
		{"options on text", func(ct *ContentType) { ct.Schema[0].Options = []string{"a"} }, "schema.0.options"},
		{"whitelist on text", func(ct *ContentType) { ct.Schema[0].BlokWhitelist = []string{"hero"} }, "schema.0.blok_whitelist"},
		{"translatable number", func(ct *ContentType) { ct.Schema[0].Type = FieldNumber }, "schema.0.translatable"},
		{"translatable bloks", func(ct *ContentType) { ct.Schema[1].Translatable = true }, "schema.1.translatable"},

		{"default wrong type for text", func(ct *ContentType) { ct.Schema[0].Default = 7 }, "schema.0.default"},
		{"default bad datetime", func(ct *ContentType) {
			ct.Schema[0].Type = FieldDatetime
			ct.Schema[0].Translatable = false
			ct.Schema[0].Default = "tomorrow"
		}, "schema.0.default"},
		{"default not in options", func(ct *ContentType) {
			ct.Schema[0].Type = FieldOption
			ct.Schema[0].Translatable = false
			ct.Schema[0].Options = []string{"a", "b"}
			ct.Schema[0].Default = "c"
		}, "schema.0.default"},
		{"default on bloks", func(ct *ContentType) { ct.Schema[1].Default = "x" }, "schema.1.default"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ct := validCT()
			tc.mutate(&ct)
			err := ct.Validate()
			if tc.wantKey == "" {
				if err != nil {
					t.Fatalf("expected valid, got %v", err)
				}
				return
			}
			v, ok := domain.AsValidation(err)
			if !ok {
				t.Fatalf("expected ValidationError, got %v", err)
			}
			if _, found := v.Details[tc.wantKey]; !found {
				t.Fatalf("expected detail on %q, got %v", tc.wantKey, v.Details)
			}
		})
	}
}
