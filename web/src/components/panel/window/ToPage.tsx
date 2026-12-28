import { useNavigate } from "@tanstack/react-router";
import { useEffect } from "react";

/** Leads to the page of an address whose window has nothing to show. `Navigate` would start again each time the page is drawn. */
export function ToPage({ page }: { page: "/files" | "/account" }): null {
  const navigate = useNavigate();
  useEffect(() => {
    navigate({ to: page, search: true, replace: true }).catch(() => undefined);
  }, [navigate, page]);
  return null;
}
