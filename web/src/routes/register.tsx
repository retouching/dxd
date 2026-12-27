import { createFileRoute, useLocation } from "@tanstack/react-router";
import { type ReactElement, useState } from "react";
import { LoggedIn } from "@/components/account/LoggedIn";
import { Register } from "@/components/account/Register";
import { FigurePage } from "@/components/FigurePage";
import { WithSite } from "@/components/WithSite";
import { chooseMascot } from "@/mascots";

interface RegisterSearch {
  mascot?: string;
}

export const Route = createFileRoute("/register")({
  validateSearch: ({ mascot }): RegisterSearch => (typeof mascot === "string" ? { mascot } : {}),
  component: RegisterRoute,
});

function RegisterRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const { mascot: key } = Route.useSearch();
  const navigate = Route.useNavigate();
  const [mascot] = useState(() => chooseMascot(key));
  const [logouts, setLogouts] = useState(0);
  const invite = useLocation({ select: ({ hash }) => hash });
  return (
    <WithSite
      key={logouts}
      api={api}
      frame={(message) => (
        <FigurePage mascot={mascot} title="Create an account">
          <div className="grid min-h-83 content-center pointer-coarse:min-h-85">{message}</div>
        </FigurePage>
      )}
    >
      {({ config, account }) =>
        account ? (
          <LoggedIn
            account={account}
            mascot={mascot}
            logOut={api.logOut}
            onLoggedOut={() => setLogouts(logouts + 1)} // the invite still waits in the address
          />
        ) : (
          <Register
            key={invite}
            config={config}
            mascot={mascot}
            invite={invite}
            register={api.register}
            logIn={api.logIn.withPassword}
            solveCaptcha={api.solveCaptcha}
            onLoggedIn={() => navigate({ to: "/files" })}
          />
        )
      }
    </WithSite>
  );
}
