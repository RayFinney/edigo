package story

import (
	"context"
	"errors"
	"testing"

	"github.com/sunzinet/edigo/internal/app/authz"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/rbac"
)

// editorCtx: content.read/write/publish under prefix "blog", type "page".
func editorCtx() context.Context {
	role := rbac.Role{ID: "r1", SpaceID: "sp", Name: "editor", Rules: []rbac.Rule{{
		Actions:      []rbac.Action{rbac.ContentRead, rbac.ContentWrite, rbac.ContentPublish},
		PathPrefix:   "blog",
		ContentTypes: []string{"page"},
	}}}
	return authz.WithPrincipal(context.Background(), authz.Principal{
		Kind: authz.KindUser, ID: "u-editor", Role: &role, HasMembership: true,
	})
}

func TestScopedCreate(t *testing.T) {
	svc, _, _ := newTestService()
	blog, err := svc.Create(rootCtx(), CreateCmd{SpaceID: "sp", Name: "Blog", Slug: "blog", IsFolder: true})
	if err != nil {
		t.Fatal(err)
	}

	// inside prefix + allowed type → ok (resulting full_slug blog/post)
	if _, err := svc.Create(editorCtx(), CreateCmd{
		SpaceID: "sp", Name: "P", Slug: "post", ParentID: &blog.ID,
		ContentTypeID: ptr("ct-page"), Content: map[string]any{"title": "x"},
	}); err != nil {
		t.Fatalf("in-scope create must pass: %v", err)
	}
	// outside prefix → 403
	if _, err := svc.Create(editorCtx(), CreateCmd{
		SpaceID: "sp", Name: "N", Slug: "news",
		ContentTypeID: ptr("ct-page"), Content: map[string]any{"title": "x"},
	}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("out-of-scope create must 403, got %v", err)
	}
	// creating the scope root itself (full_slug == prefix) is allowed
	if _, err := svc.Create(editorCtx(), CreateCmd{
		SpaceID: "sp", Name: "Sub", Slug: "sub", ParentID: &blog.ID, IsFolder: true,
	}); err != nil {
		t.Fatalf("folder inside scope must pass (type filter bypassed): %v", err)
	}
}

func TestScopedMoveBothEnds(t *testing.T) {
	svc, _, _ := newTestService()
	blog, _ := svc.Create(rootCtx(), CreateCmd{SpaceID: "sp", Name: "Blog", Slug: "blog", IsFolder: true})
	news, _ := svc.Create(rootCtx(), CreateCmd{SpaceID: "sp", Name: "News", Slug: "news", IsFolder: true})
	inside, err := svc.Create(rootCtx(), CreateCmd{
		SpaceID: "sp", Name: "P", Slug: "p", ParentID: &blog.ID,
		ContentTypeID: ptr("ct-page"), Content: map[string]any{"title": "x"},
	})
	if err != nil {
		t.Fatal(err)
	}
	outside, err := svc.Create(rootCtx(), CreateCmd{
		SpaceID: "sp", Name: "Q", Slug: "q", ParentID: &news.ID,
		ContentTypeID: ptr("ct-page"), Content: map[string]any{"title": "x"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// move OUT of scope → denied (new end fails)
	if _, err := svc.Move(editorCtx(), MoveCmd{SpaceID: "sp", ID: inside.ID, ParentID: &news.ID}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("move out of scope must 403, got %v", err)
	}
	// move INTO scope → denied (old end fails)
	if _, err := svc.Move(editorCtx(), MoveCmd{SpaceID: "sp", ID: outside.ID, ParentID: &blog.ID}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("move into scope must 403 (old end), got %v", err)
	}
	// move within scope → allowed
	sub, _ := svc.Create(rootCtx(), CreateCmd{SpaceID: "sp", Name: "Sub", Slug: "sub", ParentID: &blog.ID, IsFolder: true})
	if _, err := svc.Move(editorCtx(), MoveCmd{SpaceID: "sp", ID: inside.ID, ParentID: &sub.ID}); err != nil {
		t.Fatalf("in-scope move must pass: %v", err)
	}
}

func TestScopedReadAndPublish(t *testing.T) {
	svc, _, _ := newTestService()
	blog, _ := svc.Create(rootCtx(), CreateCmd{SpaceID: "sp", Name: "Blog", Slug: "blog", IsFolder: true})
	in, _ := svc.Create(rootCtx(), CreateCmd{
		SpaceID: "sp", Name: "In", Slug: "in", ParentID: &blog.ID,
		ContentTypeID: ptr("ct-page"), Content: map[string]any{"title": "x"},
	})
	out, _ := svc.Create(rootCtx(), CreateCmd{
		SpaceID: "sp", Name: "Out", Slug: "out",
		ContentTypeID: ptr("ct-page"), Content: map[string]any{"title": "x"},
	})

	// single-story read honors scope (U19 hardening)
	if _, err := svc.Get(editorCtx(), "sp", in.ID); err != nil {
		t.Fatalf("in-scope read must pass: %v", err)
	}
	if _, err := svc.Get(editorCtx(), "sp", out.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("out-of-scope read must 403, got %v", err)
	}
	// publish in scope passes; out of scope denied
	if _, err := svc.Publish(editorCtx(), "sp", in.ID); err != nil {
		t.Fatalf("in-scope publish must pass: %v", err)
	}
	if _, err := svc.Publish(editorCtx(), "sp", out.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("out-of-scope publish must 403, got %v", err)
	}

	// version reads honor scope too (U19 hardening)
	if _, err := svc.Update(rootCtx(), UpdateCmd{
		SpaceID: "sp", ID: in.ID, Name: "In", Content: map[string]any{"title": "y"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(rootCtx(), UpdateCmd{
		SpaceID: "sp", ID: out.ID, Name: "Out", Content: map[string]any{"title": "y"},
	}); err != nil {
		t.Fatal(err)
	}
	versions, _, err := svc.ListVersions(editorCtx(), "sp", in.ID, 1, 25)
	if err != nil || len(versions) == 0 {
		t.Fatalf("in-scope versions read must pass: %v (%d versions)", err, len(versions))
	}
	if _, err := svc.GetVersion(editorCtx(), "sp", in.ID, versions[0].ID); err != nil {
		t.Fatalf("in-scope version get must pass: %v", err)
	}
	if _, _, err := svc.ListVersions(editorCtx(), "sp", out.ID, 1, 25); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("out-of-scope versions read must 403, got %v", err)
	}
	if _, err := svc.GetVersion(editorCtx(), "sp", out.ID, "any"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("out-of-scope version get must 403, got %v", err)
	}
}

func TestZeroPrincipalFailsClosed(t *testing.T) {
	svc, _, _ := newTestService()
	blog, _ := svc.Create(rootCtx(), CreateCmd{SpaceID: "sp", Name: "Blog", Slug: "blog", IsFolder: true})
	// no principal in ctx at all → deny (U14)
	if _, err := svc.Create(context.Background(), CreateCmd{
		SpaceID: "sp", Name: "X", Slug: "x", ParentID: &blog.ID,
		ContentTypeID: ptr("ct-page"), Content: map[string]any{"title": "x"},
	}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("zero principal must fail closed, got %v", err)
	}
	// user principal without membership → deny
	noMember := authz.WithPrincipal(context.Background(), authz.Principal{Kind: authz.KindUser, ID: "u9"})
	if _, err := svc.Get(noMember, "sp", blog.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("membership-less user must fail closed, got %v", err)
	}
}
