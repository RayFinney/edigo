// Hardcoded server catalogs (docs/webhooks-and-plugins.md, domain/rbac,
// domain/webhook.AllowedHookPoints).

export const EVENT_TYPES = [
  "space.created",
  "space.updated",
  "space.deleted",
  "contenttype.created",
  "contenttype.updated",
  "contenttype.deleted",
  "story.created",
  "story.updated",
  "story.moved",
  "story.deleted",
  "story.published",
  "story.unpublished",
  "asset.uploaded",
  "asset.updated",
  "asset.deleted",
];

export const HOOK_POINTS = [
  "story.create",
  "story.update",
  "story.move",
  "story.delete",
  "story.publish",
  "story.unpublish",
  "contenttype.create",
  "contenttype.update",
  "contenttype.delete",
  "asset.update",
  "asset.delete",
  "assetfolder.create",
  "assetfolder.update",
  "assetfolder.delete",
];

export const RBAC_ACTIONS = [
  "content.read",
  "content.write",
  "content.publish",
  "assets.write",
  "types.manage",
  "space.manage",
];
