import { createFileRoute } from "@tanstack/react-router";
import { type ReactElement, useState } from "react";
import { Home } from "@/components/Home";
import { type Example, exampleConfig, exampleUploads, isExample } from "@/fake/examples";
import { fakeSend } from "@/fake/send";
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
  return (
    <Home
      key={example}
      config={exampleConfig(example)}
      mascot={mascot}
      initial={exampleUploads(example)}
      send={fakeSend}
    />
  );
}
