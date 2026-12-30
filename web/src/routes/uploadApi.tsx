import type { VNode } from "preact";
import { FigurePage } from "@/components/FigurePage";
import { UploadApi } from "@/components/pages/UploadApi";
import { WithSite } from "@/components/WithSite";
import type { PageProps } from "@/router/routes";
import { useMascot } from "@/routes/useMascot";

export function Page({ api, place }: PageProps): VNode {
  const mascot = useMascot(place);
  return (
    <WithSite
      api={api}
      frame={(message) => (
        <FigurePage mascot={mascot} title="Upload API" size="text">
          {message}
        </FigurePage>
      )}
    >
      {({ config, account }, logOut) => (
        <UploadApi
          config={config}
          account={account}
          logOut={logOut}
          mascot={mascot}
          address={api.uploads}
        />
      )}
    </WithSite>
  );
}
