"use client";

import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { api } from "./api";
import type { Asset, AssetFolder, ContentType, Space, StoryList, StoryNode } from "./types";

export function useSpaces() {
  return useQuery({
    queryKey: ["spaces"],
    queryFn: async () => (await api<{ spaces: Space[] }>("GET", "/mgmt/v1/spaces")).spaces,
  });
}

export function useSpace(spaceId: string) {
  return useQuery({
    queryKey: ["space", spaceId],
    queryFn: () => api<Space>("GET", `/mgmt/v1/spaces/${spaceId}`),
  });
}

// folderKey: "root" or a folder id. Lazy + paginated per folder [S25].
export function useStories(spaceId: string, folderKey: string, enabled = true) {
  return useInfiniteQuery({
    queryKey: ["stories", spaceId, folderKey],
    queryFn: ({ pageParam }) =>
      api<StoryList>(
        "GET",
        `/mgmt/v1/spaces/${spaceId}/stories?folder=${folderKey}&page=${pageParam}&per_page=50`,
      ),
    initialPageParam: 1,
    getNextPageParam: (last) => (last.page * last.per_page < last.total ? last.page + 1 : undefined),
    enabled,
  });
}

export function useStory(spaceId: string, storyId: string) {
  return useQuery({
    queryKey: ["story", spaceId, storyId],
    queryFn: () => api<StoryNode>("GET", `/mgmt/v1/spaces/${spaceId}/stories/${storyId}`),
  });
}

export interface AssetList {
  assets: Asset[];
  total: number;
  page: number;
  per_page: number;
}

// search overrides the folder scope (empty folder param = all assets).
export function useAssets(spaceId: string, folderKey: string, search: string) {
  const scope = search !== "" ? `search=${encodeURIComponent(search)}` : `folder=${folderKey}`;
  return useInfiniteQuery({
    queryKey: ["assets", spaceId, folderKey, search],
    queryFn: ({ pageParam }) =>
      api<AssetList>("GET", `/mgmt/v1/spaces/${spaceId}/assets?${scope}&page=${pageParam}&per_page=30`),
    initialPageParam: 1,
    getNextPageParam: (last) => (last.page * last.per_page < last.total ? last.page + 1 : undefined),
  });
}

export function useAssetFolders(spaceId: string) {
  return useQuery({
    queryKey: ["asset-folders", spaceId],
    queryFn: async () =>
      (await api<{ folders: AssetFolder[] }>("GET", `/mgmt/v1/spaces/${spaceId}/asset-folders`)).folders,
  });
}

export function useContentTypes(spaceId: string) {
  return useQuery({
    queryKey: ["types", spaceId],
    queryFn: async () =>
      (await api<{ content_types: ContentType[] }>("GET", `/mgmt/v1/spaces/${spaceId}/content-types`))
        .content_types,
  });
}
