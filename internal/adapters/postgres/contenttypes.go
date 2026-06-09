package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/contenttype"
)

// schemaField is the JSONB persistence shape of contenttype.Field.
type schemaField struct {
	Name          string   `json:"name"`
	Type          string   `json:"type"`
	Required      bool     `json:"required,omitempty"`
	Translatable  bool     `json:"translatable,omitempty"`
	Default       any      `json:"default,omitempty"`
	Options       []string `json:"options,omitempty"`
	BlokWhitelist []string `json:"blok_whitelist,omitempty"`
}

func marshalSchema(s contenttype.Schema) ([]byte, error) {
	out := make([]schemaField, len(s))
	for i, f := range s {
		out[i] = schemaField{
			Name: f.Name, Type: string(f.Type), Required: f.Required,
			Translatable: f.Translatable, Default: f.Default,
			Options: f.Options, BlokWhitelist: f.BlokWhitelist,
		}
	}
	return json.Marshal(out)
}

func unmarshalSchema(b []byte) (contenttype.Schema, error) {
	var raw []schemaField
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("postgres: decode schema: %w", err)
	}
	out := make(contenttype.Schema, len(raw))
	for i, f := range raw {
		out[i] = contenttype.Field{
			Name: f.Name, Type: contenttype.FieldType(f.Type), Required: f.Required,
			Translatable: f.Translatable, Default: f.Default,
			Options: f.Options, BlokWhitelist: f.BlokWhitelist,
		}
	}
	return out, nil
}

type ContentTypeRepo struct {
	tm *TxManager
}

func NewContentTypeRepo(tm *TxManager) *ContentTypeRepo { return &ContentTypeRepo{tm: tm} }

func (r *ContentTypeRepo) Insert(ctx context.Context, ct contenttype.ContentType) error {
	schema, err := marshalSchema(ct.Schema)
	if err != nil {
		return err
	}
	_, err = r.tm.DB(ctx).Exec(ctx, `
		INSERT INTO content_types (id, space_id, name, slug, kind, schema, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		ct.ID, ct.SpaceID, ct.Name, ct.Slug, string(ct.Kind), schema, ct.CreatedAt, ct.UpdatedAt)
	return mapError(err)
}

func (r *ContentTypeRepo) Update(ctx context.Context, ct contenttype.ContentType) error {
	schema, err := marshalSchema(ct.Schema)
	if err != nil {
		return err
	}
	tag, err := r.tm.DB(ctx).Exec(ctx, `
		UPDATE content_types SET name = $3, schema = $4, updated_at = $5
		WHERE id = $1 AND space_id = $2`,
		ct.ID, ct.SpaceID, ct.Name, schema, ct.UpdatedAt)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *ContentTypeRepo) Delete(ctx context.Context, spaceID, id string) error {
	tag, err := r.tm.DB(ctx).Exec(ctx,
		`DELETE FROM content_types WHERE id = $1 AND space_id = $2`, id, spaceID)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

const contentTypeColumns = `id, space_id, name, slug, kind, schema, created_at, updated_at`

func (r *ContentTypeRepo) scan(row interface{ Scan(...any) error }) (contenttype.ContentType, error) {
	var ct contenttype.ContentType
	var kind string
	var schema []byte
	if err := row.Scan(&ct.ID, &ct.SpaceID, &ct.Name, &ct.Slug, &kind, &schema, &ct.CreatedAt, &ct.UpdatedAt); err != nil {
		return contenttype.ContentType{}, mapError(err)
	}
	ct.Kind = contenttype.Kind(kind)
	s, err := unmarshalSchema(schema)
	if err != nil {
		return contenttype.ContentType{}, err
	}
	ct.Schema = s
	return ct, nil
}

func (r *ContentTypeRepo) Get(ctx context.Context, spaceID, id string) (contenttype.ContentType, error) {
	row := r.tm.DB(ctx).QueryRow(ctx,
		`SELECT `+contentTypeColumns+` FROM content_types WHERE id = $1 AND space_id = $2`, id, spaceID)
	return r.scan(row)
}

// GetBySlug resolves a type by its slug (component name in story content).
func (r *ContentTypeRepo) GetBySlug(ctx context.Context, spaceID, slug string) (contenttype.ContentType, error) {
	row := r.tm.DB(ctx).QueryRow(ctx,
		`SELECT `+contentTypeColumns+` FROM content_types WHERE slug = $1 AND space_id = $2`, slug, spaceID)
	return r.scan(row)
}

func (r *ContentTypeRepo) List(ctx context.Context, spaceID string) ([]contenttype.ContentType, error) {
	rows, err := r.tm.DB(ctx).Query(ctx,
		`SELECT `+contentTypeColumns+` FROM content_types WHERE space_id = $1 ORDER BY created_at`, spaceID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	var out []contenttype.ContentType
	for rows.Next() {
		ct, err := r.scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ct)
	}
	return out, rows.Err()
}

func (r *ContentTypeRepo) NestableSlugs(ctx context.Context, spaceID string) ([]string, error) {
	rows, err := r.tm.DB(ctx).Query(ctx,
		`SELECT slug FROM content_types WHERE space_id = $1 AND kind = 'nestable'`, spaceID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, mapError(err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *ContentTypeRepo) CountStoriesUsing(ctx context.Context, spaceID, id string) (int, error) {
	var n int
	err := r.tm.DB(ctx).QueryRow(ctx, `
		SELECT count(*) FROM stories
		WHERE space_id = $1 AND content_type_id = $2 AND deleted_at IS NULL`, spaceID, id).Scan(&n)
	if err != nil {
		return 0, mapError(err)
	}
	return n, nil
}
