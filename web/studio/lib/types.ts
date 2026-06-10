// DTO shapes from the management API (docs/api/management.md).

export interface PreviewTarget {
  name: string;
  prefix: string;
  template: string; // http(s) URL containing {slug}
}

export interface Space {
  id: string;
  name: string;
  slug: string;
  default_language: string;
  languages: string[];
  preview_targets: PreviewTarget[];
  created_at: string;
  updated_at: string;
}

export type FieldType =
  | "text"
  | "textarea"
  | "richtext"
  | "number"
  | "boolean"
  | "datetime"
  | "option"
  | "link"
  | "asset"
  | "bloks"
  | "reference";

export interface Field {
  name: string;
  type: FieldType;
  required?: boolean;
  translatable?: boolean;
  default?: unknown;
  options?: string[];
  blok_whitelist?: string[];
}

export interface ContentType {
  id: string;
  name: string;
  slug: string;
  kind: "root" | "nestable";
  schema: Field[];
  created_at: string;
  updated_at: string;
}

export interface StoryNode {
  id: string;
  uuid: string;
  space_id: string;
  name: string;
  slug: string;
  full_slug: string;
  is_folder: boolean;
  parent_id: string | null;
  content_type_id: string | null;
  position: number;
  content?: Record<string, unknown>;
  published_at: string | null;
  created_at: string;
  updated_at: string;
}

export interface StoryList {
  stories: StoryNode[];
  total: number;
  page: number;
  per_page: number;
}

export interface Asset {
  id: string;
  filename: string;
  content_type: string;
  size_bytes: number;
  width: number | null;
  height: number | null;
  folder_id: string | null;
  alt: Record<string, string> | null;
  url: string;
  created_at: string;
}

export interface AssetFolder {
  id: string;
  name: string;
  parent_id: string | null;
}
