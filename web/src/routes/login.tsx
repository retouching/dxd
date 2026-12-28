import type { ReactElement } from "react";
import { LoggedIn } from "@/components/account/LoggedIn";
import { Login } from "@/components/account/Login";
import { FigurePage } from "@/components/FigurePage";
import { WithSite } from "@/components/WithSite";
import { useRouter } from "@/router/routerContext";
import type { PageProps } from "@/router/routes";
import { useMascot } from "@/routes/useMascot";

export function Page({ api, place }: PageProps): ReactElement {
  const { go, goBackTo } = useRouter();
  const mascot = useMascot(place);
  const { next } = place.state;
  return (
    <WithSite
      api={api}
      frame={(message) => (
        <FigurePage mascot={mascot} title="Log in">
          <div className="grid min-h-68 content-center">{message}</div>
        </FigurePage>
      )}
    >
      {({ config, account }) =>
        account ? (
          <LoggedIn
            account={account}
            mascot={mascot}
            logOut={api.logOut}
            onLoggedOut={() => go("/")}
          />
        ) : (
          <Login
            config={config}
            mascot={mascot}
            logIn={api.logIn}
            solveCaptcha={api.solveCaptcha}
            onLoggedIn={() => (next ? goBackTo(next) : go("/files"))}
          />
        )
      }
    </WithSite>
  );
}
