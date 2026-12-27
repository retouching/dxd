import { createFileRoute, useLocation } from "@tanstack/react-router";
import { type ReactElement, useState } from "react";
import { DeleteFile } from "@/components/DeleteFile";
import { WithConfig } from "@/components/WithConfig";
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
    <WithConfig api={api} mascot={mascot} label="Deletion">
      {(config) => (
        <DeleteFile
          key={code}
          config={config}
          mascot={mascot}
          code={code}
          deleteByLink={api.deleteByLink}
        />
      )}
    </WithConfig>
  );
}
