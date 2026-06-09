// Package examples ships reference hooks proving the extension surface.
package examples

import (
	"context"

	appstory "github.com/sunzinet/edigo/internal/app/story"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/story"
)

type StoryGetter interface {
	Get(ctx context.Context, spaceID, id string) (story.Story, error)
}

// RequireFieldOnPublish returns a Before hook for story.publish that vetoes
// publishing while the draft lacks a non-empty value for the given field.
// Wired in main when EDIGO_HOOK_REQUIRE_FIELD is set.
func RequireFieldOnPublish(field string, stories StoryGetter) func(ctx context.Context, cmd any) (any, error) {
	return func(ctx context.Context, cmd any) (any, error) {
		pc, ok := cmd.(appstory.PublishCmd)
		if !ok {
			return cmd, nil
		}
		st, err := stories.Get(ctx, pc.SpaceID, pc.ID)
		if err != nil {
			return nil, err
		}
		if st.IsFolder {
			return cmd, nil // the use case rejects folders itself
		}
		val, has := st.Content[field]
		if !has || val == nil || val == "" {
			return nil, domain.Validationf(field, "required by hook require-field before publishing")
		}
		return cmd, nil
	}
}
