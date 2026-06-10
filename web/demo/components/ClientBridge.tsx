"use client";

// Mounted only in draft mode. Props are limited to {story, allowedOrigins} —
// no tokens or secrets ever cross into the client bundle [B11].

import { EdigoComponent, useEdigoStory, type Story } from "@edigo/sdk-react";
import { components, rootBlok } from "./blocks";

export default function ClientBridge({ story, allowedOrigins }: { story: Story; allowedOrigins: string[] }) {
  const live = useEdigoStory(story, { allowedOrigins });
  return <EdigoComponent blok={rootBlok(live)} components={components} />;
}
