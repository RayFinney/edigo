"use client";

import { useParams } from "next/navigation";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { MembersTab } from "@/components/settings/members-tab";
import { PreviewTab } from "@/components/settings/preview-tab";
import { RemoteHooksTab } from "@/components/settings/remote-hooks-tab";
import { RolesTab } from "@/components/settings/roles-tab";
import { TokensTab } from "@/components/settings/tokens-tab";
import { WebhooksTab } from "@/components/settings/webhooks-tab";

export default function SettingsPage() {
  const { spaceId } = useParams<{ spaceId: string }>();

  return (
    <div className="mx-auto max-w-4xl">
      <h1 className="mb-4 text-xl font-semibold">Settings</h1>
      <Tabs defaultValue="preview">
        <TabsList>
          <TabsTrigger value="preview">Preview</TabsTrigger>
          <TabsTrigger value="tokens">Tokens</TabsTrigger>
          <TabsTrigger value="webhooks">Webhooks</TabsTrigger>
          <TabsTrigger value="remote-hooks">Remote hooks</TabsTrigger>
          <TabsTrigger value="roles">Roles</TabsTrigger>
          <TabsTrigger value="members">Members</TabsTrigger>
        </TabsList>
        <TabsContent value="preview">
          <PreviewTab spaceId={spaceId} />
        </TabsContent>
        <TabsContent value="tokens">
          <TokensTab spaceId={spaceId} />
        </TabsContent>
        <TabsContent value="webhooks">
          <WebhooksTab spaceId={spaceId} />
        </TabsContent>
        <TabsContent value="remote-hooks">
          <RemoteHooksTab spaceId={spaceId} />
        </TabsContent>
        <TabsContent value="roles">
          <RolesTab spaceId={spaceId} />
        </TabsContent>
        <TabsContent value="members">
          <MembersTab spaceId={spaceId} />
        </TabsContent>
      </Tabs>
    </div>
  );
}
