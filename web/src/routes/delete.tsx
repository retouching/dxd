import { createFileRoute, useLocation } from "@tanstack/react-router";
import { type ReactElement, useState } from "react";
import { DeleteFile } from "@/components/DeleteFile";
import { Page } from "@/components/Page";
import { WithSite } from "@/components/WithSite";
import { chooseMascot } from "@/mascots";

interface DeleteSearch {
  mascot?: string;
}

export const Route = createFileRoute("/delete")({
  validateSearch: ({ mascot }): DeleteSearch => (typeof mascot === "string" ? { mascot } : {}),
  component: DeleteRoute,
});

function DeleteRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const { mascot: key } = Route.useSearch();
  const [mascot] = useState(() => chooseMascot(key));
  const code = useLocation({ select: ({ hash }) => hash });
  return (
    <WithSite
      api={api}
      frame={(message, loading) => (
        <Page mascot={mascot} busy={loading} label="Deletion">
          {message}
        </Page>
      )}
    >
      {({ config, account }) => (
        <DeleteFile
          key={code}
          config={config}
          account={account}
          mascot={mascot}
          code={code}
          deleteByLink={api.deleteByLink}
        />
      )}
    </WithSite>
  );
}
