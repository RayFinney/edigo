// Delivery API helpers. SERVER-SIDE ONLY: options.token is a delivery or
// preview token and must never reach client bundles — call these from server
// components, route handlers, or getServerSideProps [B11].

export interface Story {
  uuid: string;
  name: string;
  slug: string;
  full_slug: string;
  content_type: string;
  published_at?: string | null;
  content: Record<string, unknown>;
  [key: string]: unknown;
}

export interface EdigoFetchOptions {
  baseUrl: string;
  token: string;
  version?: "published" | "draft";
  language?: string;
  fetch?: typeof globalThis.fetch;
}

export interface StoryListOptions extends EdigoFetchOptions {
  startsWith?: string;
  contentType?: string;
  page?: number;
  perPage?: number;
}

export interface StoryList {
  stories: Story[];
  total: number;
  page: number;
  per_page: number;
}

function buildURL(baseUrl: string, path: string, params: Record<string, string | undefined>): URL {
  const url = new URL(baseUrl.replace(/\/+$/, "") + path);
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined) url.searchParams.set(key, value);
  }
  return url;
}

async function get(url: URL, options: EdigoFetchOptions): Promise<Response> {
  const doFetch = options.fetch ?? globalThis.fetch;
  return doFetch(url.toString(), {
    headers: { Authorization: `Bearer ${options.token}`, Accept: "application/json" },
  });
}

// GET /cdn/v1/stories/{full_slug}. Returns null on 404, throws on other
// failures (status only — bodies are not surfaced).
export async function fetchStory(slug: string, options: EdigoFetchOptions): Promise<Story | null> {
  const path = "/cdn/v1/stories/" + slug.split("/").map(encodeURIComponent).join("/");
  const url = buildURL(options.baseUrl, path, { version: options.version, language: options.language });
  const res = await get(url, options);
  if (res.status === 404) return null;
  if (!res.ok) throw new Error(`edigo: fetchStory ${slug} failed with status ${res.status}`);
  const body = (await res.json()) as { story: Story };
  return body.story;
}

// GET /cdn/v1/stories with list filters.
export async function fetchStories(options: StoryListOptions): Promise<StoryList> {
  const url = buildURL(options.baseUrl, "/cdn/v1/stories", {
    version: options.version,
    language: options.language,
    starts_with: options.startsWith,
    content_type: options.contentType,
    page: options.page?.toString(),
    per_page: options.perPage?.toString(),
  });
  const res = await get(url, options);
  if (!res.ok) throw new Error(`edigo: fetchStories failed with status ${res.status}`);
  return (await res.json()) as StoryList;
}
