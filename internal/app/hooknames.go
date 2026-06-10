package app

// Hook point names — the public contract for synchronous extensions.
// Constants are added as their use cases land; document new ones in the
// README "Extending edigo" section.
const (
	HookSpaceCreate = "space.create"
	HookSpaceUpdate = "space.update"
	HookSpaceDelete = "space.delete"

	HookTokenCreate = "token.create"
	HookTokenRevoke = "token.revoke"

	HookContentTypeCreate = "contenttype.create"
	HookContentTypeUpdate = "contenttype.update"
	HookContentTypeDelete = "contenttype.delete"

	HookStoryCreate    = "story.create"
	HookStoryUpdate    = "story.update"
	HookStoryMove      = "story.move"
	HookStoryDelete    = "story.delete"
	HookStoryPublish   = "story.publish"
	HookStoryUnpublish = "story.unpublish"

	HookAssetUpload       = "asset.upload"
	HookAssetUpdate       = "asset.update"
	HookAssetDelete       = "asset.delete"
	HookAssetFolderCreate = "assetfolder.create"
	HookAssetFolderUpdate = "assetfolder.update"
	HookAssetFolderDelete = "assetfolder.delete"

	HookUserCreate       = "user.create"
	HookUserUpdate       = "user.update"
	HookUserDelete       = "user.delete"
	HookRoleCreate       = "role.create"
	HookRoleUpdate       = "role.update"
	HookRoleDelete       = "role.delete"
	HookMembershipCreate = "membership.create"
	HookMembershipDelete = "membership.delete"

	HookWebhookCreate    = "webhook.create"
	HookWebhookUpdate    = "webhook.update"
	HookWebhookDelete    = "webhook.delete"
	HookRemoteHookCreate = "remotehook.create"
	HookRemoteHookUpdate = "remotehook.update"
	HookRemoteHookDelete = "remotehook.delete"
)
