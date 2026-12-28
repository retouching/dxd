import type { ComponentChildren, LooseAnchorHTMLAttributes, TargetedMouseEvent } from "preact";
import type { Address } from "@/router/addresses";
import type { Move } from "@/router/router";
import { usePlace, useRouter } from "@/router/routerContext";

/** The props of an anchor that goes somewhere. */
export interface LinkProps extends Omit<LooseAnchorHTMLAttributes, "href" | "role"> {
  href: string;
  children?: ComponentChildren;
}

/** What a link to a page of the site needs. */
export interface ToPage extends Omit<LinkProps, "href">, Move {
  to: Address;
}

/** Gives the props of an anchor that opens a page without loading the site again. The code of the page loads as soon as somebody points at the link. */
export function useLink({ to, search, replace, still, state, ...props }: ToPage): LinkProps {
  const router = useRouter();
  const { path } = usePlace();
  const prepare = (): void => router.prepare(to);
  return {
    "aria-current": path === to ? "page" : undefined,
    onPointerEnter: prepare,
    onFocus: prepare,
    ...props,
    href: router.hrefOf(to, search),
    onClick: (event: TargetedMouseEvent<HTMLAnchorElement>) => {
      props.onClick?.(event);
      const elsewhere = event.metaKey || event.ctrlKey || event.shiftKey || event.altKey;
      if (event.defaultPrevented || event.button !== 0 || elsewhere || props.target === "_blank") {
        return;
      }
      event.preventDefault();
      return router.go(to, {
        ...(search && { search }),
        ...(replace && { replace }),
        ...(still && { still }),
        ...(state && { state }),
      });
    },
  };
}
