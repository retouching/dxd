import type { ComponentChildren, VNode } from "preact";

export interface SettingRow {
  /** For rows that can have the same title. */
  id?: string;
  title: string;
  /** Its state, in a few words. */
  text: ComponentChildren;
  /** One button or one link, with `ROW_BUTTON` of look.ts. */
  action?: ComponentChildren;
}

/** Things that have a name, a state and one action. */
export function SettingRows({
  label,
  rows,
}: {
  label: string;
  rows: readonly SettingRow[];
}): VNode {
  return (
    <ul aria-label={label}>
      {rows.map(({ id, title, text, action }) => (
        <li
          key={id ?? title}
          className="border-ink flex min-h-14 items-center justify-between gap-3 border-t-2 border-dotted py-2 first:border-t-0"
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
