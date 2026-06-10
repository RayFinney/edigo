// Package contenttype holds the schema system: content-type definitions
// whose schemas validate story content.
package contenttype

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sunzinet/edigo/internal/domain"
)

type Kind string

const (
	// KindRoot types are addressable stories; KindNestable types are bloks
	// usable inside bloks fields.
	KindRoot     Kind = "root"
	KindNestable Kind = "nestable"
)

type FieldType string

const (
	FieldText      FieldType = "text"
	FieldTextarea  FieldType = "textarea"
	FieldRichtext  FieldType = "richtext"
	FieldNumber    FieldType = "number"
	FieldBoolean   FieldType = "boolean"
	FieldDatetime  FieldType = "datetime"
	FieldOption    FieldType = "option"
	FieldAsset     FieldType = "asset"
	FieldLink      FieldType = "link"
	FieldBloks     FieldType = "bloks"
	FieldReference FieldType = "reference"
)

var fieldTypes = []FieldType{
	FieldText, FieldTextarea, FieldRichtext, FieldNumber, FieldBoolean,
	FieldDatetime, FieldOption, FieldAsset, FieldLink, FieldBloks, FieldReference,
}

// translatableTypes are the value-shaped field types that may carry
// per-language variants.
var translatableTypes = []FieldType{FieldText, FieldTextarea, FieldRichtext, FieldOption, FieldLink}

type Field struct {
	Name          string
	Type          FieldType
	Required      bool
	Translatable  bool
	Default       any
	Options       []string // option type only
	BlokWhitelist []string // bloks type only; empty = any nestable type
}

// Schema is an ordered list of field definitions.
type Schema []Field

var (
	slugPattern      = regexp.MustCompile(`^[a-z0-9-]+$`)
	fieldNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
)

// reservedFieldNames are structural keys of component instances plus JS
// prototype-chain names that match the field-name pattern (S29) — content
// keyed by them would be hostile to every JS consumer.
var reservedFieldNames = []string{"component", "_uid", "constructor", "prototype"}

// maxSchemaFields bounds schema size (S30).
const maxSchemaFields = 100

type ContentType struct {
	ID        string
	SpaceID   string
	Name      string
	Slug      string
	Kind      Kind
	Schema    Schema
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (ct *ContentType) Validate() error {
	v := &domain.ValidationError{}
	if ct.Name == "" {
		v.Add("name", "must not be empty")
	}
	if !slugPattern.MatchString(ct.Slug) {
		v.Add("slug", "must match ^[a-z0-9-]+$")
	}
	if ct.Kind != KindRoot && ct.Kind != KindNestable {
		v.Add("kind", "must be root or nestable")
	}
	ct.Schema.validateInto(v)
	if v.Empty() {
		return nil
	}
	return v
}

// Field returns the definition with the given name.
func (s Schema) Field(name string) (Field, bool) {
	for _, f := range s {
		if f.Name == name {
			return f, true
		}
	}
	return Field{}, false
}

func (s Schema) Validate() error {
	v := &domain.ValidationError{}
	s.validateInto(v)
	if v.Empty() {
		return nil
	}
	return v
}

func (s Schema) validateInto(v *domain.ValidationError) {
	if len(s) > maxSchemaFields {
		v.Add("schema", fmt.Sprintf("at most %d fields", maxSchemaFields))
	}
	seen := map[string]bool{}
	for i, f := range s {
		key := fmt.Sprintf("schema.%d", i)
		if !fieldNamePattern.MatchString(f.Name) {
			v.Add(key+".name", "must match ^[a-z][a-z0-9_]*$")
		} else {
			if slices.Contains(reservedFieldNames, f.Name) {
				v.Add(key+".name", f.Name+" is reserved")
			}
			if strings.Contains(f.Name, "__i18n__") {
				v.Add(key+".name", "must not contain __i18n__")
			}
			if seen[f.Name] {
				v.Add(key+".name", "duplicate field name "+f.Name)
			}
			seen[f.Name] = true
		}
		if !slices.Contains(fieldTypes, f.Type) {
			v.Add(key+".type", "unknown field type "+string(f.Type))
			continue
		}
		if f.Type == FieldOption && len(f.Options) == 0 {
			v.Add(key+".options", "option fields require options")
		}
		if f.Type != FieldOption && len(f.Options) > 0 {
			v.Add(key+".options", "options are only valid on option fields")
		}
		if f.Type != FieldBloks && len(f.BlokWhitelist) > 0 {
			v.Add(key+".blok_whitelist", "blok_whitelist is only valid on bloks fields")
		}
		if f.Translatable && !slices.Contains(translatableTypes, f.Type) {
			v.Add(key+".translatable", string(f.Type)+" fields cannot be translatable")
		}
		if f.Default != nil {
			validateDefault(v, key, f)
		}
	}
}

func validateDefault(v *domain.ValidationError, key string, f Field) {
	switch f.Type {
	case FieldText, FieldTextarea, FieldLink:
		if _, ok := f.Default.(string); !ok {
			v.Add(key+".default", "must be a string")
		}
	case FieldNumber:
		switch f.Default.(type) {
		case float64, int, int64:
		default:
			v.Add(key+".default", "must be a number")
		}
	case FieldBoolean:
		if _, ok := f.Default.(bool); !ok {
			v.Add(key+".default", "must be a boolean")
		}
	case FieldDatetime:
		s, ok := f.Default.(string)
		if !ok {
			v.Add(key+".default", "must be an RFC3339 string")
			return
		}
		if _, err := time.Parse(time.RFC3339, s); err != nil {
			v.Add(key+".default", "must be an RFC3339 string")
		}
	case FieldOption:
		s, ok := f.Default.(string)
		if !ok || !slices.Contains(f.Options, s) {
			v.Add(key+".default", "must be one of the declared options")
		}
	default:
		v.Add(key+".default", "defaults are not supported for "+string(f.Type)+" fields")
	}
}
