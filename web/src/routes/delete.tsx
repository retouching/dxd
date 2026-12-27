import { createFileRoute, useLocation } from "@tanstack/react-router";
import { type ReactElement, useState } from "react";
import { DeleteFile } from "@/components/DeleteFile";
import { fakeDelete } from "@/fake/delete";
import { exampleConfig } from "@/fake/examples";
import { chooseMascot } from "@/mascots";

interface DeleteSearch {
  mascot?: string;
}

export const Route = createFileRoute("/delete")({
  validateSearch: ({ mascot }): DeleteSearch => (typeof mascot === "string" ? { mascot } : {}),
  component: DeleteRoute,
});

function DeleteRoute(): ReactElement {
  const { mascot: key } = Route.useSearch();
  const [mascot] = useState(() => chooseMascot(key));
  const code = useLocation({ select: ({ hash }) => hash });
  return (
    <DeleteFile
      key={code}
      config={exampleConfig()}
      mascot={mascot}
      code={code}
      deleteByLink={fakeDelete}
    />
  );
}
