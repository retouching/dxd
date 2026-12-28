import type { VNode } from "preact";
import { useState } from "preact/hooks";
import { LoggedIn } from "@/components/account/LoggedIn";
import { Register } from "@/components/account/Register";
import { FigurePage } from "@/components/FigurePage";
import { WithSite } from "@/components/WithSite";
import { useRouter } from "@/router/routerContext";
import type { PageProps } from "@/router/routes";
import { useMascot } from "@/routes/useMascot";

export function Page({ api, place }: PageProps): VNode {
  const { go } = useRouter();
  const mascot = useMascot(place);
  const [logouts, setLogouts] = useState(0);
  const { hash: invite } = place;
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
            onLoggedIn={() => go("/files")}
          />
        )
      }
    </WithSite>
  );
}
