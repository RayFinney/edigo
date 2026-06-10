package rbac

import "testing"

func editorRole() Role {
	return Role{
		ID: "r1", SpaceID: "sp", Name: "editor",
		Rules: []Rule{{
			Actions:      []Action{ContentRead, ContentWrite, ContentPublish},
			PathPrefix:   "blog",
			ContentTypes: []string{"page"},
		}},
	}
}

func TestAllowsBoundaries(t *testing.T) {
	r := editorRole()
	cases := []struct {
		name           string
		action         Action
		slug, ctSlug   string
		want           bool
	}{
		{"scope root", ContentWrite, "blog", "page", true},
		{"inside subtree", ContentWrite, "blog/post-1", "page", true},
		{"deep inside", ContentPublish, "blog/2026/post", "page", true},
		{"sibling with shared prefix", ContentWrite, "blog-x", "page", false},
		{"outside subtree", ContentWrite, "news/post", "page", false},
		{"wrong type", ContentWrite, "blog/post", "article", false},
		{"folder passes type filter", ContentWrite, "blog/sub", "", true},
		{"folder outside prefix", ContentWrite, "news", "", false},
		{"unlisted action", TypesManage, "blog", "page", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := r.Allows(tc.action, tc.slug, tc.ctSlug); got != tc.want {
				t.Fatalf("Allows(%s, %q, %q) = %v, want %v", tc.action, tc.slug, tc.ctSlug, got, tc.want)
			}
		})
	}
}

func TestAllowsEmptyPrefixAndTypes(t *testing.T) {
	r := Role{Rules: []Rule{{Actions: []Action{ContentWrite}}}}
	if !r.Allows(ContentWrite, "anything/at/all", "any-type") {
		t.Fatal("empty prefix + empty types must allow everywhere")
	}
}

func TestNonContentActionsIgnoreScope(t *testing.T) {
	r := Role{Rules: []Rule{{Actions: []Action{AssetsWrite, SpaceManage}, PathPrefix: "blog", ContentTypes: []string{"page"}}}}
	if !r.Allows(AssetsWrite, "", "") || !r.Allows(SpaceManage, "", "") {
		t.Fatal("non-content actions must ignore scope")
	}
}

func TestAllowsAction(t *testing.T) {
	r := editorRole()
	if !r.AllowsAction(ContentWrite) || r.AllowsAction(SpaceManage) {
		t.Fatal("AllowsAction wrong")
	}
}

func TestRoleValidate(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Role)
		valid  bool
	}{
		{"valid", func(r *Role) {}, true},
		{"empty prefix valid", func(r *Role) { r.Rules[0].PathPrefix = "" }, true},
		{"no rules", func(r *Role) { r.Rules = nil }, false},
		{"no actions", func(r *Role) { r.Rules[0].Actions = nil }, false},
		{"unknown action", func(r *Role) { r.Rules[0].Actions = []Action{"content.destroy"} }, false},
		{"bad prefix uppercase", func(r *Role) { r.Rules[0].PathPrefix = "Blog" }, false},
		{"bad prefix trailing slash", func(r *Role) { r.Rules[0].PathPrefix = "blog/" }, false},
		{"empty type slug", func(r *Role) { r.Rules[0].ContentTypes = []string{""} }, false},
		{"empty name", func(r *Role) { r.Name = "" }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := editorRole()
			tc.mutate(&r)
			if err := r.Validate(); (err == nil) != tc.valid {
				t.Fatalf("valid=%v, err=%v", tc.valid, err)
			}
		})
	}
}
