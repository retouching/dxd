import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

export function NotFound(): ReactElement {
  return (
    <>
      <div aria-hidden="true" className="ground fixed inset-0 -z-10" />
      <main className="mx-auto grid min-h-svh max-w-[600px] content-center justify-items-center gap-6 px-4">
        <h1 className="pixel-16 border-ink bg-paper border-2 px-4 py-3 font-bold">
          There is no page at this address
        </h1>
        <Link
          to="/"
          className="border-ink bg-paper hover:text-accent-dark border-2 px-4 py-3 underline underline-offset-4"
        >
          Go to the home page
        </Link>
      </main>
    </>
  );
}
