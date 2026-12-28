import type { ReactElement } from "react";
import { Reset } from "@/components/account/Reset";
import { FigurePage } from "@/components/FigurePage";
import { WithSite } from "@/components/WithSite";
import type { PageProps } from "@/router/routes";
import { useMascot } from "@/routes/useMascot";

export function Page({ api, place }: PageProps): ReactElement {
  const mascot = useMascot(place);
  const { hash: code } = place;
  return (
    <WithSite
      api={api}
      frame={(message) => (
        <FigurePage mascot={mascot} title="Choose a new password">
          <div className="grid min-h-63 content-center pointer-coarse:min-h-65">{message}</div>
        </FigurePage>
      )}
    >
      {({ config }) => (
        <Reset
          key={code}
          config={config}
          mascot={mascot}
          code={code}
          resetPassword={api.resetPassword}
          solveCaptcha={api.solveCaptcha}
        />
      )}
    </WithSite>
  );
}
