import { createFileRoute } from "@tanstack/react-router";
import { type ReactElement, useMemo, useState } from "react";
import { Home } from "@/components/Home";
import { ExampleCaptcha } from "@/fake/ExampleCaptcha";
import { type Example, exampleConfig, exampleUploads, isExample } from "@/fake/examples";
import { fakeServer } from "@/fake/send";
import { chooseMascot } from "@/mascots";

interface HomeSearch {
  example?: Example;
  mascot?: string;
}

export const Route = createFileRoute("/")({
  validateSearch: ({ example, mascot }): HomeSearch => ({
    ...(isExample(example) && { example }),
    ...(typeof mascot === "string" && { mascot }),
  }),
  component: HomeRoute,
});

function HomeRoute(): ReactElement {
  const { example, mascot: key } = Route.useSearch();
  const [mascot] = useState(() => chooseMascot(key));
  const config = useMemo(() => exampleConfig(example), [example]);
  const server = useMemo(() => fakeServer(config.captcha), [config]);
  return (
    <Home
      key={example}
      config={config}
      mascot={mascot}
      initial={exampleUploads(example)}
      send={server.send}
      Captcha={ExampleCaptcha}
      solveCaptcha={server.solveCaptcha}
    />
  );
}
