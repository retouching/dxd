import { createFileRoute, useLocation } from "@tanstack/react-router";
import { type ReactElement, useState } from "react";
import { Reset } from "@/components/account/Reset";
import { FigurePage } from "@/components/FigurePage";
import { WithSite } from "@/components/WithSite";
import { chooseMascot } from "@/mascots";

interface ResetSearch {
  mascot?: string;
}

export const Route = createFileRoute("/reset")({
  validateSearch: ({ mascot }): ResetSearch => (typeof mascot === "string" ? { mascot } : {}),
  component: ResetRoute,
});

function ResetRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const { mascot: key } = Route.useSearch();
  const [mascot] = useState(() => chooseMascot(key));
  const code = useLocation({ select: ({ hash }) => hash });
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
