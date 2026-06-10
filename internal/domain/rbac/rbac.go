// Package rbac holds the role model and the permission decision logic.
package rbac

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sunzinet/edigo/internal/domain"
)

type Action string

const (
	ContentRead    Action = "content.read"
	ContentWrite   Action = "content.write"
	ContentPublish Action = "content.publish"
	AssetsWrite    Action = "assets.write"
	TypesManage    Action = "types.manage"
	SpaceManage    Action = "space.manage"
)

var AllActions = []Action{ContentRead, ContentWrite, ContentPublish, AssetsWrite, TypesManage, SpaceManage}

// contentActions are subject to path-prefix / content-type scoping; all
// other actions are space-wide.
var contentActions = []Action{ContentRead, ContentWrite, ContentPublish}

func IsContentAction(a Action) bool { return slices.Contains(contentActions, a) }

// Rule grants actions, optionally scoped (content actions only) to a story
// subtree (PathPrefix on full_slug, "" = whole space) and content types
// (slugs, empty = all).
type Rule struct {
	Actions      []Action
	PathPrefix   string
	ContentTypes []string
}

type Role struct {
	ID        string
	SpaceID   string
	Name      string
	Rules     []Rule
	CreatedAt time.Time
	UpdatedAt time.Time
}

var prefixPattern = regexp.MustCompile(`^$|^[a-z0-9-]+(/[a-z0-9-]+)*$`)

func (r *Role) Validate() error {
	v := &domain.ValidationError{}
	if strings.TrimSpace(r.Name) == "" || len(r.Name) > 100 {
		v.Add("name", "must be 1-100 characters")
	}
	if len(r.Rules) == 0 {
		v.Add("rules", "at least one rule is required")
	}
	for i, rule := range r.Rules {
		if len(rule.Actions) == 0 {
			v.Add("rules."+itoa(i)+".actions", "at least one action is required")
		}
		for _, a := range rule.Actions {
			if !slices.Contains(AllActions, a) {
				v.Add("rules."+itoa(i)+".actions", "unknown action "+string(a))
			}
		}
		if !prefixPattern.MatchString(rule.PathPrefix) {
			v.Add("rules."+itoa(i)+".path_prefix", "must be a slug path like blog or blog/news")
		}
		for _, ct := range rule.ContentTypes {
			if strings.TrimSpace(ct) == "" {
				v.Add("rules."+itoa(i)+".content_types", "type slugs must not be empty")
			}
		}
	}
	if v.Empty() {
		return nil
	}
	return v
}

// AllowsAction reports whether any rule grants the action, ignoring scope
// (the route-guard level check).
func (r *Role) AllowsAction(a Action) bool {
	for _, rule := range r.Rules {
		if slices.Contains(rule.Actions, a) {
			return true
		}
	}
	return false
}

// Allows is the fine-grained decision. Non-content actions ignore scope.
// For content actions, the rule's prefix must match fullSlug on an exact
// segment boundary ("blog" matches "blog" and "blog/x", never "blog-x"),
// and the type list must admit ctSlug (folders pass with ctSlug "").
func (r *Role) Allows(a Action, fullSlug, ctSlug string) bool {
	for _, rule := range r.Rules {
		if !slices.Contains(rule.Actions, a) {
			continue
		}
		if !IsContentAction(a) {
			return true
		}
		if prefixMatches(rule.PathPrefix, fullSlug) && typeMatches(rule.ContentTypes, ctSlug) {
			return true
		}
	}
	return false
}

func prefixMatches(prefix, slug string) bool {
	if prefix == "" {
		return true
	}
	return slug == prefix || strings.HasPrefix(slug, prefix+"/")
}

func typeMatches(types []string, ctSlug string) bool {
	if len(types) == 0 || ctSlug == "" { // folders carry no type
		return true
	}
	return slices.Contains(types, ctSlug)
}

func itoa(i int) string { return strconv.Itoa(i) }
