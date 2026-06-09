package assetdelivery

import (
	"net/url"
	"testing"

	"github.com/sunzinet/edigo/internal/domain"
)

func TestParseTransform(t *testing.T) {
	cases := []struct {
		name    string
		query   string
		want    Transform
		wantErr string // failing Details key
	}{
		{"width only", "w=800", Transform{Width: 800, Fit: "cover"}, ""},
		{"full set", "w=800&h=600&fit=contain&q=70&format=avif", Transform{Width: 800, Height: 600, Fit: "contain", Quality: 70, Format: "avif"}, ""},
		{"auto format", "w=10&format=auto", Transform{Width: 10, Fit: "cover"}, ""},
		{"unknown param", "w=10&sharpen=5", Transform{}, "sharpen"},
		{"width zero", "w=0", Transform{}, "w"},
		{"width over max", "w=4001", Transform{}, "w"},
		{"height not int", "h=abc", Transform{}, "h"},
		{"quality over", "q=101", Transform{}, "q"},
		{"bad fit", "fit=stretch", Transform{}, "fit"},
		{"bad format", "format=bmp", Transform{}, "format"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			params, _ := url.ParseQuery(tc.query)
			got, err := ParseTransform(params)
			if tc.wantErr != "" {
				v, ok := domain.AsValidation(err)
				if !ok {
					t.Fatalf("expected validation error, got %v", err)
				}
				if _, found := v.Details[tc.wantErr]; !found {
					t.Fatalf("expected detail on %q, got %v", tc.wantErr, v.Details)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("ParseTransform(%q) = %+v, %v; want %+v", tc.query, got, err, tc.want)
			}
		})
	}
}
