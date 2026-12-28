import type { ReactElement } from "react";
import { DeleteFile } from "@/components/DeleteFile";
import { Page } from "@/components/Page";
import { WithSite } from "@/components/WithSite";
import type { PageProps } from "@/router/routes";
import { useMascot } from "@/routes/useMascot";

function DeleteRoute({ api, place }: PageProps): ReactElement {
  const mascot = useMascot(place);
  const { hash: code } = place;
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

export { DeleteRoute as Page };
