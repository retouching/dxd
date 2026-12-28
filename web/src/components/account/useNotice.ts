import type { RefObject } from "preact";
import { useRef, useState } from "preact/hooks";
import { flushSync } from "@/library/flushSync";

interface NoticeState<Notice> {
  notice: Notice | undefined;
  /** The title of the notice. */
  heading: RefObject<HTMLHeadingElement | null>;
  /** Shows a notice. The focus goes to its title, because the form that had it is gone. */
  show: (notice: Notice) => void;
}

/** What a page shows instead of its form, from the start or once the form is over. */
export function useNotice<Notice>(first: () => Notice | undefined): NoticeState<Notice> {
  const [notice, setNotice] = useState(first);
  const heading = useRef<HTMLHeadingElement>(null);
  return {
    notice,
    heading,
    show: (next) => {
      flushSync(() => setNotice(() => next));
      heading.current?.focus();
    },
  };
}
