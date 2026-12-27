import { createFileRoute } from "@tanstack/react-router";
import { type ReactElement, useState } from "react";
import { FigurePage } from "@/components/FigurePage";
import { LoggedIn } from "@/components/login/LoggedIn";
import { Login } from "@/components/login/Login";
import { WithSite } from "@/components/WithSite";
import { chooseMascot } from "@/mascots";

interface LoginSearch {
  mascot?: string;
}

export const Route = createFileRoute("/login")({
  validateSearch: ({ mascot }): LoginSearch => (typeof mascot === "string" ? { mascot } : {}),
  component: LoginRoute,
});

function LoginRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const { mascot: key } = Route.useSearch();
  const navigate = Route.useNavigate();
  const [mascot] = useState(() => chooseMascot(key));
  const goHome = (): Promise<void> => navigate({ to: "/" });
  return (
    <WithSite
      api={api}
      frame={(message) => (
        <FigurePage mascot={mascot} title="Log in">
          <div className="grid min-h-77 content-center">{message}</div>
        </FigurePage>
      )}
    >
      {({ config, account }) =>
        account ? (
          <LoggedIn account={account} mascot={mascot} logOut={api.logOut} onLoggedOut={goHome} />
        ) : (
          <Login
            config={config}
            mascot={mascot}
            logIn={api.logIn}
            solveCaptcha={api.solveCaptcha}
            onLoggedIn={goHome}
          />
        )
      }
    </WithSite>
  );
}
