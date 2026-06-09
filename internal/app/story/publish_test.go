package story

import (
	"context"
	"slices"
	"testing"

	"github.com/sunzinet/edigo/internal/app/apptest"
	"github.com/sunzinet/edigo/internal/domain"
)

func TestPublishCopiesDraftAndGatesRequired(t *testing.T) {
	svc, repo, outbox := newTestService()

	// draft without the required title saves fine…
	st, err := svc.Create(context.Background(), CreateCmd{
		SpaceID: "sp", Name: "S", Slug: "s", ContentTypeID: ptr("ct-page"),
		Content: map[string]any{"title__i18n__de": "Hallo"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// …but publishing it hits the required gate
	_, err = svc.Publish(context.Background(), "sp", st.ID)
	v, ok := domain.AsValidation(err)
	if !ok {
		t.Fatalf("expected validation error, got %v", err)
	}
	if _, found := v.Details["title"]; !found {
		t.Fatalf("expected title required detail, got %v", v.Details)
	}

	// complete the draft, publish succeeds, published == draft
	if _, err := svc.Update(context.Background(), UpdateCmd{
		SpaceID: "sp", ID: st.ID, Name: "S",
		Content: map[string]any{"title": "Hi", "title__i18n__de": "Hallo"},
	}); err != nil {
		t.Fatal(err)
	}
	published, err := svc.Publish(context.Background(), "sp", st.ID)
	if err != nil {
		t.Fatal(err)
	}
	if published.PublishedAt == nil || published.PublishedContent["title"] != "Hi" {
		t.Fatalf("publish did not freeze draft: %+v", published)
	}
	// versions: one save + one publish
	actions := []string{}
	for _, ver := range repo.versions {
		actions = append(actions, ver.Action)
	}
	if !slices.Equal(actions, []string{"save", "publish"}) {
		t.Fatalf("expected [save publish], got %v", actions)
	}
	// published event carries the language context
	last := outbox.Events[len(outbox.Events)-1]
	if last.Type() != "story.published" {
		t.Fatalf("expected story.published, got %s", last.Type())
	}

	// unpublish clears
	un, err := svc.Unpublish(context.Background(), "sp", st.ID)
	if err != nil {
		t.Fatal(err)
	}
	if un.PublishedAt != nil || un.PublishedContent != nil {
		t.Fatal("unpublish must clear published state")
	}
}

func TestPublishFolderRejected(t *testing.T) {
	svc, _, _ := newTestService()
	folder, _ := svc.Create(context.Background(), CreateCmd{SpaceID: "sp", Name: "F", Slug: "f", IsFolder: true})
	if _, err := svc.Publish(context.Background(), "sp", folder.ID); err == nil {
		t.Fatal("expected folder publish rejection")
	}
}

func TestRestoreGoesThroughUpdate(t *testing.T) {
	hooks := &apptest.Hooks{}
	svc, repo := newTestServiceWithHooks(hooks)

	st, err := svc.Create(context.Background(), CreateCmd{
		SpaceID: "sp", Name: "S", Slug: "s", ContentTypeID: ptr("ct-page"),
		Content: map[string]any{"title": "v1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(context.Background(), UpdateCmd{SpaceID: "sp", ID: st.ID, Name: "S", Content: map[string]any{"title": "v2"}}); err != nil {
		t.Fatal(err)
	}

	// restore the only recorded version (the "v2" save snapshot)
	restored, err := svc.Restore(context.Background(), "sp", st.ID, repo.versions[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Content["title"] != "v2" {
		t.Fatalf("restored content = %v", restored.Content)
	}
	// restore ran through the Update use case: its hook fired and a new
	// version row was appended
	if !slices.Contains(hooks.AfterCalls, "story.update") {
		t.Fatalf("expected story.update hook during restore, got %v", hooks.AfterCalls)
	}
	if len(repo.versions) != 2 {
		t.Fatalf("expected 2 versions after restore, got %d", len(repo.versions))
	}
}
