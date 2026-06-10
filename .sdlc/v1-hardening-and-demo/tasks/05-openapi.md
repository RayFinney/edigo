# Task 05 - OpenAPI

docs/api/openapi.yaml: OpenAPI 3.0.3, servers note (same-origin/proxy), securitySchemes (bearerToken; cookieAuth edigo_session + X-CSRF-Token header documented in description), tags per resource, ALL routes from server.go (mgmt: auth/users/spaces/tokens/content-types/stories incl versions+restore+move+publish+lock/assets/asset-folders/webhooks+deliveries/remote-hooks/roles/members; delivery: stories list/get, assets+transform params), DTO schemas at resource level (content as free-form object), standard error responses (401/403/404/409/413/422/429). web/docs: route /api/openapi rendering the spec — use @scalar/api-reference-react if it installs cleanly in Next 15 (client component, force-dynamic), else fall back to a styled endpoint-listing page generated from the yaml at request time (js-yaml) + download link to the raw file (serve via route handler reading ../../docs/api/openapi.yaml). Sidebar: API reference section gains OpenAPI entry. docs/api/{management,delivery}.md link to it.
Commit: task 05: openapi document + docs embed.

## Security constraints
- No realistic example secrets (placeholders only; grep-checked) [R16]. Scalar try-it disabled or warned [R17]. Spec unauthenticated by design [R18].
