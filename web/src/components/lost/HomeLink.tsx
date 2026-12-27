import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

export function HomeLink(): ReactElement {
  return (
    <Link
      to="/"
      className="bevel border-ink bg-accent text-on-accent hover:bg-accent-dark hover:text-paper grid min-h-11 grid-cols-1 place-items-center border-2 px-4 py-2 font-bold"
    >
      <span className="w-even">Go to the home page</span>
    </Link>
  );
}
