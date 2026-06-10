"use client";

import { useQuery } from "@tanstack/react-query";
import { api } from "./api";
import type { ContentType, Space } from "./types";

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

export function useContentTypes(spaceId: string) {
  return useQuery({
    queryKey: ["types", spaceId],
    queryFn: async () =>
      (await api<{ content_types: ContentType[] }>("GET", `/mgmt/v1/spaces/${spaceId}/content-types`))
        .content_types,
  });
}
