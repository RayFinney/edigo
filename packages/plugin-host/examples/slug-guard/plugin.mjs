// slug-guard — the reference edigo plugin.
//
// Registers two behaviors:
//  1. Before story.update: vetoes the save while the draft title contains
//     "TODO". (Why story.update and not story.publish? The publish command
//     carries only {SpaceID, ID} by design — remote hooks cannot read or
//     mutate content at publish time. Guarding the draft at save time is
//     the supported pattern; combine with failure_mode "closed".)
//  2. On story.published: logs the event; when SLUG_GUARD_EVENTS_FILE is
//     set, appends the event type (used by edigo's cross-language test).
//
// Run:  EDIGO_PLUGIN_SECRET=<secret> node plugin.mjs   (PORT defaults 4242)
import { appendFileSync } from "node:fs";
import { createPluginHost, Veto } from "../../dist/index.js";

// Comma-separated: one secret per edigo registration (webhook + remote hook).
const secrets = (process.env.EDIGO_PLUGIN_SECRET ?? "").split(",").filter(Boolean);
if (secrets.length === 0) {
  console.error("EDIGO_PLUGIN_SECRET is required");
  process.exit(1);
}

const host = createPluginHost({ secret: secrets });

host.onBefore("story.update", (cmd) => {
  const title = cmd?.Content?.title;
  if (typeof title === "string" && title.includes("TODO")) {
    throw new Veto("title still contains TODO");
  }
});

host.onEvent("story.published", (envelope, deliveryId) => {
  console.log(`[slug-guard] ${envelope.type} ${envelope.entity_id} (delivery ${deliveryId}, actor ${envelope.actor})`);
  if (process.env.SLUG_GUARD_EVENTS_FILE) {
    appendFileSync(process.env.SLUG_GUARD_EVENTS_FILE, envelope.type + "\n");
  }
});

const port = Number(process.env.PORT ?? 4242);
host.listen(port);
console.log(`[slug-guard] listening on 127.0.0.1:${port}`);
