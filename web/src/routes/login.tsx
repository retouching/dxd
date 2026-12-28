import { createFileRoute, useLocation, useRouter } from "@tanstack/react-router";
import { type ReactElement, useState } from "react";
import { LoggedIn } from "@/components/account/LoggedIn";
import { Login } from "@/components/account/Login";
import { FigurePage } from "@/components/FigurePage";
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
  const { history } = useRouter();
  const next = useLocation({ select: ({ state }) => state.next });
  const [mascot] = useState(() => chooseMascot(key));
  return (
    <WithSite
      api={api}
      frame={(message) => (
        <FigurePage mascot={mascot} title="Log in">
          <div className="grid min-h-77 content-center pointer-coarse:min-h-79">{message}</div>
        </FigurePage>
      )}
    >
      {({ config, account }) =>
        account ? (
          <LoggedIn
            account={account}
            mascot={mascot}
            logOut={api.logOut}
            onLoggedOut={() => navigate({ to: "/" })}
          />
        ) : (
          <Login
            config={config}
            mascot={mascot}
            logIn={api.logIn}
            solveCaptcha={api.solveCaptcha}
            onLoggedIn={() => (next ? history.replace(next) : navigate({ to: "/files" }))}
          />
        )
      }
    </WithSite>
  );
}
