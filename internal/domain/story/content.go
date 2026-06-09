package story

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/contenttype"
)

// MaxContentDepth bounds recursion through nested bloks (DoS guard, T11).
const MaxContentDepth = 32

type Mode int

const (
	// ModeDraft skips required-field enforcement; drafts may be incomplete.
	ModeDraft Mode = iota
	// ModePublish enforces the full schema including required fields.
	ModePublish
)

// Resolver resolves a component slug to the schema of a *nestable* content
// type in the same space. ok is false for unknown or non-nestable slugs;
// err signals infrastructure failure (propagated, never a validation error).
type Resolver func(slug string) (contenttype.Schema, bool, error)

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ValidateContent checks a content tree against its schema: unknown keys
// rejected, per-type value checks, bloks recursion via resolve, i18n keys
// checked against translatable fields and declared languages. Field keys in
// the returned ValidationError are JSON paths (e.g. "body.0.headline").
func ValidateContent(schema contenttype.Schema, resolve Resolver, languages []string, defaultLang string, content map[string]any, mode Mode) error {
	v := &domain.ValidationError{}
	if err := validateLevel(v, schema, resolve, languages, defaultLang, content, mode, "", 0, false); err != nil {
		return err // infrastructure error from resolver
	}
	if v.Empty() {
		return nil
	}
	return v
}

func joinPath(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func validateLevel(v *domain.ValidationError, schema contenttype.Schema, resolve Resolver, languages []string, defaultLang string, content map[string]any, mode Mode, path string, depth int, nested bool) error {
	if depth > MaxContentDepth {
		v.Add(joinPath(path, "content"), fmt.Sprintf("exceeds maximum nesting depth %d", MaxContentDepth))
		return nil
	}
	for key, val := range content {
		switch {
		case key == "_uid":
			if s, ok := val.(string); !ok || s == "" {
				v.Add(joinPath(path, key), "must be a non-empty string")
			}
		case key == "component":
			// Valid only inside blok elements, where the caller has already
			// checked it before recursing.
			if !nested {
				v.Add(joinPath(path, key), "unknown field")
			}
		case strings.Contains(key, i18nSeparator):
			validateI18nEntry(v, schema, languages, defaultLang, key, val, joinPath(path, key))
		default:
			f, ok := schema.Field(key)
			if !ok {
				v.Add(joinPath(path, key), "unknown field")
				continue
			}
			if err := validateValue(v, f, resolve, languages, defaultLang, val, mode, joinPath(path, key), depth); err != nil {
				return err
			}
		}
	}
	if mode == ModePublish {
		for _, f := range schema {
			if f.Required && isEmptyValue(content[f.Name]) {
				v.Add(joinPath(path, f.Name), "required field is missing or empty")
			}
		}
	}
	return nil
}

func validateI18nEntry(v *domain.ValidationError, schema contenttype.Schema, languages []string, defaultLang, key string, val any, path string) {
	base, lang, ok := SplitI18nKey(key)
	if !ok {
		v.Add(path, "malformed i18n key")
		return
	}
	f, found := schema.Field(base)
	if !found {
		v.Add(path, "unknown field "+base)
		return
	}
	if !f.Translatable {
		v.Add(path, base+" is not translatable")
		return
	}
	if !slices.Contains(languages, lang) {
		v.Add(path, "language "+lang+" is not declared for this space")
		return
	}
	if lang == defaultLang {
		v.Add(path, "default-language values belong in the base field")
		return
	}
	checkScalarType(v, f, val, path)
}

func validateValue(v *domain.ValidationError, f contenttype.Field, resolve Resolver, languages []string, defaultLang string, val any, mode Mode, path string, depth int) error {
	if val == nil {
		return nil // emptiness is handled by the publish-mode required check
	}
	if f.Type != contenttype.FieldBloks && f.Type != contenttype.FieldReference {
		checkScalarType(v, f, val, path)
		return nil
	}
	arr, ok := val.([]any)
	if !ok {
		v.Add(path, "must be an array")
		return nil
	}
	if f.Type == contenttype.FieldReference {
		for i, el := range arr {
			s, ok := el.(string)
			if !ok || !uuidPattern.MatchString(s) {
				// v1 stores references without dereferencing them; any
				// future resolution must stay space-scoped (T13).
				v.Add(fmt.Sprintf("%s.%d", path, i), "must be a story UUID")
			}
		}
		return nil
	}
	for i, el := range arr {
		elPath := fmt.Sprintf("%s.%d", path, i)
		m, ok := el.(map[string]any)
		if !ok {
			v.Add(elPath, "must be a component object")
			continue
		}
		comp, _ := m["component"].(string)
		if comp == "" {
			v.Add(elPath+".component", "component is required")
			continue
		}
		if len(f.BlokWhitelist) > 0 && !slices.Contains(f.BlokWhitelist, comp) {
			v.Add(elPath+".component", comp+" is not allowed here")
			continue
		}
		subSchema, found, err := resolve(comp)
		if err != nil {
			return err
		}
		if !found {
			v.Add(elPath+".component", comp+" is not a nestable content type")
			continue
		}
		if _, hasUID := m["_uid"]; !hasUID {
			v.Add(elPath+"._uid", "missing (run EnsureUIDs before validation)")
		}
		if err := validateLevel(v, subSchema, resolve, languages, defaultLang, m, mode, elPath, depth+1, true); err != nil {
			return err
		}
	}
	return nil
}

func checkScalarType(v *domain.ValidationError, f contenttype.Field, val any, path string) {
	switch f.Type {
	case contenttype.FieldText, contenttype.FieldTextarea, contenttype.FieldLink:
		if _, ok := val.(string); !ok {
			v.Add(path, "must be a string")
		}
	case contenttype.FieldAsset:
		// asset refs are UUID strings, existence-checked at the app layer
		if s, ok := val.(string); !ok || (s != "" && !uuidPattern.MatchString(s)) {
			v.Add(path, "must be an asset UUID")
		}
	case contenttype.FieldRichtext:
		if _, ok := val.(map[string]any); !ok {
			v.Add(path, "must be a richtext document object")
		}
	case contenttype.FieldNumber:
		switch val.(type) {
		case float64, int, int64:
		default:
			v.Add(path, "must be a number")
		}
	case contenttype.FieldBoolean:
		if _, ok := val.(bool); !ok {
			v.Add(path, "must be a boolean")
		}
	case contenttype.FieldDatetime:
		s, ok := val.(string)
		if !ok {
			v.Add(path, "must be an RFC3339 string")
			return
		}
		if _, err := time.Parse(time.RFC3339, s); err != nil {
			v.Add(path, "must be an RFC3339 string")
		}
	case contenttype.FieldOption:
		s, ok := val.(string)
		if !ok || !slices.Contains(f.Options, s) {
			v.Add(path, "must be one of the declared options")
		}
	}
}

func isEmptyValue(val any) bool {
	switch t := val.(type) {
	case nil:
		return true
	case string:
		return t == ""
	case []any:
		return len(t) == 0
	case map[string]any:
		return len(t) == 0
	default:
		return false
	}
}

// EnsureUIDs walks bloks fields (schema-driven — opaque richtext documents
// are never touched) and assigns a generated _uid to every component
// instance that lacks one. Malformed shapes are skipped; validation reports
// them afterwards.
func EnsureUIDs(schema contenttype.Schema, resolve Resolver, content map[string]any, newID func() string) error {
	return ensureUIDs(schema, resolve, content, newID, 0)
}

func ensureUIDs(schema contenttype.Schema, resolve Resolver, content map[string]any, newID func() string, depth int) error {
	if depth > MaxContentDepth {
		return nil
	}
	for _, f := range schema {
		if f.Type != contenttype.FieldBloks {
			continue
		}
		arr, ok := content[f.Name].([]any)
		if !ok {
			continue
		}
		for _, el := range arr {
			m, ok := el.(map[string]any)
			if !ok {
				continue
			}
			if _, has := m["_uid"]; !has {
				m["_uid"] = newID()
			}
			comp, _ := m["component"].(string)
			if comp == "" {
				continue
			}
			subSchema, found, err := resolve(comp)
			if err != nil {
				return err
			}
			if found {
				if err := ensureUIDs(subSchema, resolve, m, newID, depth+1); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
