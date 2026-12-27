import type { ReactElement } from "react";
import { Icon } from "@/components/Icon";
import type { IconName } from "@/components/icons";
import { SQUARE } from "@/components/panel/look";
import type { Page } from "@/library/types";

interface PagerProps {
  page: Page<unknown>;
  onPage: (page: number) => void;
}

/** Says which items are visible, with a button for the pages around. */
export function Pager({ page, onPage }: PagerProps): ReactElement {
  const { items, number, size, total } = page;
  const first = (number - 1) * size + 1;
  const last = first + items.length - 1;
  const format = new Intl.NumberFormat("en").format;
  return (
    <div className="border-ink flex min-h-11 items-center justify-between gap-3 border-t-2 border-dotted pt-3">
      <p className="tabular-nums">
        {first === last ? format(first) : `${format(first)} to ${format(last)}`} of {format(total)}
      </p>
      {total > size && (
        <div className="flex gap-1.5">
          <Turn
            icon="before"
            name="Previous page"
            to={number - 1}
            open={number > 1}
            onPage={onPage}
          />
          <Turn icon="after" name="Next page" to={number + 1} open={last < total} onPage={onPage} />
        </div>
      )}
    </div>
  );
}

interface TurnProps {
  icon: IconName;
  name: string;
  to: number;
  /** Whether this page exists. */
  open: boolean;
  onPage: (page: number) => void;
}

function Turn({ icon, name, to, open, onPage }: TurnProps): ReactElement {
  return (
    <button
      type="button"
      aria-label={name}
      title={name}
      disabled={!open}
      onClick={() => onPage(to)}
      className={SQUARE}
    >
      <Icon name={icon} />
    </button>
  );
}
