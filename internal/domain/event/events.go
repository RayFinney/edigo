package event

// Payload rule (security): ids, slugs, language context only — never raw
// tokens, never full story content. There is intentionally no token event.

// SpaceScopedTypes is the webhook-deliverable catalog: every event that
// belongs to a space. user.* is deliberately excluded (W16) — instance
// events never leave through a space integration surface.
var SpaceScopedTypes = []string{
	"space.created", "space.updated", "space.deleted",
	"contenttype.created", "contenttype.updated", "contenttype.deleted",
	"story.created", "story.updated", "story.moved", "story.deleted",
	"story.published", "story.unpublished",
	"asset.uploaded", "asset.updated", "asset.deleted",
	"role.created", "role.updated", "role.deleted",
	"membership.created", "membership.deleted",
	"webhook.created", "webhook.updated", "webhook.deleted",
	"remotehook.created", "remotehook.updated", "remotehook.deleted",
}

// InstanceTypes are space-less events (audit-only; not webhook-deliverable).
var InstanceTypes = []string{"user.created", "user.updated", "user.deleted"}

// --- Space lifecycle ---

type SpaceCreated struct {
	Space string `json:"space_id"`
	Slug  string `json:"slug"`
}

func (e SpaceCreated) Type() string     { return "space.created" }
func (e SpaceCreated) SpaceID() string  { return e.Space }
func (e SpaceCreated) EntityID() string { return e.Space }

type SpaceUpdated struct {
	Space string `json:"space_id"`
	Slug  string `json:"slug"`
}

func (e SpaceUpdated) Type() string     { return "space.updated" }
func (e SpaceUpdated) SpaceID() string  { return e.Space }
func (e SpaceUpdated) EntityID() string { return e.Space }

type SpaceDeleted struct {
	Space string `json:"space_id"`
	Slug  string `json:"slug"`
}

func (e SpaceDeleted) Type() string     { return "space.deleted" }
func (e SpaceDeleted) SpaceID() string  { return e.Space }
func (e SpaceDeleted) EntityID() string { return e.Space }

// --- ContentType lifecycle ---

type ContentTypeCreated struct {
	Space string `json:"space_id"`
	ID    string `json:"content_type_id"`
	Slug  string `json:"slug"`
}

func (e ContentTypeCreated) Type() string     { return "contenttype.created" }
func (e ContentTypeCreated) SpaceID() string  { return e.Space }
func (e ContentTypeCreated) EntityID() string { return e.ID }

type ContentTypeUpdated struct {
	Space string `json:"space_id"`
	ID    string `json:"content_type_id"`
	Slug  string `json:"slug"`
}

func (e ContentTypeUpdated) Type() string     { return "contenttype.updated" }
func (e ContentTypeUpdated) SpaceID() string  { return e.Space }
func (e ContentTypeUpdated) EntityID() string { return e.ID }

type ContentTypeDeleted struct {
	Space string `json:"space_id"`
	ID    string `json:"content_type_id"`
	Slug  string `json:"slug"`
}

func (e ContentTypeDeleted) Type() string     { return "contenttype.deleted" }
func (e ContentTypeDeleted) SpaceID() string  { return e.Space }
func (e ContentTypeDeleted) EntityID() string { return e.ID }

// --- Story lifecycle ---

type StoryCreated struct {
	Space    string `json:"space_id"`
	ID       string `json:"story_id"`
	FullSlug string `json:"full_slug"`
	IsFolder bool   `json:"is_folder"`
}

func (e StoryCreated) Type() string     { return "story.created" }
func (e StoryCreated) SpaceID() string  { return e.Space }
func (e StoryCreated) EntityID() string { return e.ID }

type StoryUpdated struct {
	Space    string `json:"space_id"`
	ID       string `json:"story_id"`
	FullSlug string `json:"full_slug"`
}

func (e StoryUpdated) Type() string     { return "story.updated" }
func (e StoryUpdated) SpaceID() string  { return e.Space }
func (e StoryUpdated) EntityID() string { return e.ID }

type StoryMoved struct {
	Space       string `json:"space_id"`
	ID          string `json:"story_id"`
	OldFullSlug string `json:"old_full_slug"`
	NewFullSlug string `json:"new_full_slug"`
}

func (e StoryMoved) Type() string     { return "story.moved" }
func (e StoryMoved) SpaceID() string  { return e.Space }
func (e StoryMoved) EntityID() string { return e.ID }

type StoryDeleted struct {
	Space    string `json:"space_id"`
	ID       string `json:"story_id"`
	FullSlug string `json:"full_slug"`
}

func (e StoryDeleted) Type() string     { return "story.deleted" }
func (e StoryDeleted) SpaceID() string  { return e.Space }
func (e StoryDeleted) EntityID() string { return e.ID }

type StoryPublished struct {
	Space    string `json:"space_id"`
	ID       string `json:"story_id"`
	FullSlug string `json:"full_slug"`
	// Languages lists the translation languages present in the published
	// content (the space default is implied).
	Languages []string `json:"languages"`
}

func (e StoryPublished) Type() string     { return "story.published" }
func (e StoryPublished) SpaceID() string  { return e.Space }
func (e StoryPublished) EntityID() string { return e.ID }

type StoryUnpublished struct {
	Space    string `json:"space_id"`
	ID       string `json:"story_id"`
	FullSlug string `json:"full_slug"`
}

func (e StoryUnpublished) Type() string     { return "story.unpublished" }
func (e StoryUnpublished) SpaceID() string  { return e.Space }
func (e StoryUnpublished) EntityID() string { return e.ID }

// --- Asset lifecycle ---
// Filename in payloads is the sanitized value (log-safe by construction).

type AssetUploaded struct {
	Space       string `json:"space_id"`
	ID          string `json:"asset_id"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
}

func (e AssetUploaded) Type() string     { return "asset.uploaded" }
func (e AssetUploaded) SpaceID() string  { return e.Space }
func (e AssetUploaded) EntityID() string { return e.ID }

type AssetUpdated struct {
	Space       string `json:"space_id"`
	ID          string `json:"asset_id"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
}

func (e AssetUpdated) Type() string     { return "asset.updated" }
func (e AssetUpdated) SpaceID() string  { return e.Space }
func (e AssetUpdated) EntityID() string { return e.ID }

type AssetDeleted struct {
	Space       string `json:"space_id"`
	ID          string `json:"asset_id"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
}

func (e AssetDeleted) Type() string     { return "asset.deleted" }
func (e AssetDeleted) SpaceID() string  { return e.Space }
func (e AssetDeleted) EntityID() string { return e.ID }

// --- User / RBAC lifecycle ---
// PII rule (U23): user events carry ids only — never emails or names.
// User events have no space; SpaceID is empty.

type UserCreated struct {
	ID string `json:"user_id"`
}

func (e UserCreated) Type() string     { return "user.created" }
func (e UserCreated) SpaceID() string  { return "" }
func (e UserCreated) EntityID() string { return e.ID }

type UserUpdated struct {
	ID string `json:"user_id"`
}

func (e UserUpdated) Type() string     { return "user.updated" }
func (e UserUpdated) SpaceID() string  { return "" }
func (e UserUpdated) EntityID() string { return e.ID }

type UserDeleted struct {
	ID string `json:"user_id"`
}

func (e UserDeleted) Type() string     { return "user.deleted" }
func (e UserDeleted) SpaceID() string  { return "" }
func (e UserDeleted) EntityID() string { return e.ID }

type RoleCreated struct {
	Space string `json:"space_id"`
	ID    string `json:"role_id"`
}

func (e RoleCreated) Type() string     { return "role.created" }
func (e RoleCreated) SpaceID() string  { return e.Space }
func (e RoleCreated) EntityID() string { return e.ID }

type RoleUpdated struct {
	Space string `json:"space_id"`
	ID    string `json:"role_id"`
}

func (e RoleUpdated) Type() string     { return "role.updated" }
func (e RoleUpdated) SpaceID() string  { return e.Space }
func (e RoleUpdated) EntityID() string { return e.ID }

type RoleDeleted struct {
	Space string `json:"space_id"`
	ID    string `json:"role_id"`
}

func (e RoleDeleted) Type() string     { return "role.deleted" }
func (e RoleDeleted) SpaceID() string  { return e.Space }
func (e RoleDeleted) EntityID() string { return e.ID }

type MembershipCreated struct {
	Space  string `json:"space_id"`
	ID     string `json:"membership_id"`
	UserID string `json:"user_id"`
	RoleID string `json:"role_id"`
}

func (e MembershipCreated) Type() string     { return "membership.created" }
func (e MembershipCreated) SpaceID() string  { return e.Space }
func (e MembershipCreated) EntityID() string { return e.ID }

type MembershipDeleted struct {
	Space  string `json:"space_id"`
	ID     string `json:"membership_id"`
	UserID string `json:"user_id"`
}

func (e MembershipDeleted) Type() string     { return "membership.deleted" }
func (e MembershipDeleted) SpaceID() string  { return e.Space }
func (e MembershipDeleted) EntityID() string { return e.ID }

// --- Webhook / remote-hook lifecycle ---
// Payloads carry ids only — never URLs (may embed creds) or secrets (W13).

type WebhookCreated struct {
	Space string `json:"space_id"`
	ID    string `json:"webhook_id"`
}

func (e WebhookCreated) Type() string     { return "webhook.created" }
func (e WebhookCreated) SpaceID() string  { return e.Space }
func (e WebhookCreated) EntityID() string { return e.ID }

type WebhookUpdated struct {
	Space string `json:"space_id"`
	ID    string `json:"webhook_id"`
}

func (e WebhookUpdated) Type() string     { return "webhook.updated" }
func (e WebhookUpdated) SpaceID() string  { return e.Space }
func (e WebhookUpdated) EntityID() string { return e.ID }

type WebhookDeleted struct {
	Space string `json:"space_id"`
	ID    string `json:"webhook_id"`
}

func (e WebhookDeleted) Type() string     { return "webhook.deleted" }
func (e WebhookDeleted) SpaceID() string  { return e.Space }
func (e WebhookDeleted) EntityID() string { return e.ID }

type RemoteHookCreated struct {
	Space string `json:"space_id"`
	ID    string `json:"remote_hook_id"`
}

func (e RemoteHookCreated) Type() string     { return "remotehook.created" }
func (e RemoteHookCreated) SpaceID() string  { return e.Space }
func (e RemoteHookCreated) EntityID() string { return e.ID }

type RemoteHookUpdated struct {
	Space string `json:"space_id"`
	ID    string `json:"remote_hook_id"`
}

func (e RemoteHookUpdated) Type() string     { return "remotehook.updated" }
func (e RemoteHookUpdated) SpaceID() string  { return e.Space }
func (e RemoteHookUpdated) EntityID() string { return e.ID }

type RemoteHookDeleted struct {
	Space string `json:"space_id"`
	ID    string `json:"remote_hook_id"`
}

func (e RemoteHookDeleted) Type() string     { return "remotehook.deleted" }
func (e RemoteHookDeleted) SpaceID() string  { return e.Space }
func (e RemoteHookDeleted) EntityID() string { return e.ID }
