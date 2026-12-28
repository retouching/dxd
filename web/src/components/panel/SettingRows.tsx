import type { ReactElement, ReactNode } from "react";

export interface SettingRow {
  title: string;
  /** Its state, in a few words. */
  text: ReactNode;
  /** One button or one link, with `ROW_BUTTON` of look.ts. */
  action?: ReactNode;
}

/** Things that have a name, a state and one action. */
export function SettingRows({
  label,
  rows,
}: {
  label: string;
  rows: readonly SettingRow[];
}): ReactElement {
  return (
    <ul aria-label={label}>
      {rows.map(({ title, text, action }) => (
        <li
          key={title}
          className="border-ink flex min-h-14 items-center justify-between gap-3 border-t-2 border-dotted py-2"
        >
          <div className="min-w-0">
            <b className="wrap-anywhere">{title}</b>
            <p className="text-pretty">{text}</p>
          </div>
          {action}
        </li>
      ))}
    </ul>
  );
}
