import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { buttonLook } from "@/components/buttonLook";

export function HomeLink(): ReactElement {
  return (
    <Link
      to="/"
      className={`${buttonLook("main")} grid min-h-11 grid-cols-1 place-items-center px-4 py-2`}
    >
      <span className="w-even">Go to the home page</span>
    </Link>
  );
}
