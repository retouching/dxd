import type { ComponentChildren, VNode } from "preact";
import type { Selection } from "@/library/useSelection";

export interface Column<Item> {
  title: string;
  /** Puts the values at the end of the column, for numbers. */
  end?: true;
  value: (item: Item) => ComponentChildren;
}

interface RowsProps<Item> {
  /** What the list is, for a screen reader. */
  label: string;
  /** The title of the column of the names. */
  title: string;
  items: readonly Item[];
  picture?: (item: Item) => ComponentChildren;
  name: (item: Item) => ComponentChildren;
  /** A phone shows this text below the name, in the place of the columns. */
  summary: (item: Item) => string;
  columns: readonly Column<Item>[];
  /** The buttons of a row. */
  actions?: (item: Item) => ComponentChildren;
  /** Adds a box to each row. */
  selection?: Selection;
  /** The name of an item in the label of its box. */
  nameOf?: (item: Item) => string;
}

const ROW = "min-[720px]:col-span-full min-[720px]:grid min-[720px]:grid-cols-subgrid";

/** A list with columns, which become one text on a phone. */
export function Rows<Item extends { id: string }>({
  label,
  title,
  items,
  picture,
  name,
  summary,
  columns,
  actions,
  selection,
  nameOf = ({ id }) => id,
}: RowsProps<Item>): VNode {
  const boxes = selection?.picking ? "" : "max-[719px]:hidden";
  const template = [
    selection && "auto",
    picture && "auto",
    "minmax(0, 1fr)",
    ...columns.map(() => "auto"),
    actions && "auto",
  ];
  const chosen = items.filter(({ id }) => selection?.chosen.has(id));
  return (
    <div
      className="gap-x-3 min-[720px]:grid"
      style={{ gridTemplateColumns: template.filter(Boolean).join(" ") }}
    >
      <div
        className={`${ROW} border-ink bg-paper tall:sticky top-0 z-1 border-b-2 border-dotted pt-1 pb-1.5 font-bold max-[719px]:hidden`}
      >
        {selection && (
          <Box
            label={`Choose every item of this page`}
            checked={chosen.length === items.length}
            onChange={(all) => selection.set(all ? items.map(({ id }) => id) : [])}
          />
        )}
        {picture && <span />}
        <span aria-hidden="true">{title}</span>
        {columns.map(({ title: column, end }) => (
          <span key={column} aria-hidden="true" className={end && "text-right"}>
            {column}
          </span>
        ))}
        {actions && <span />}
      </div>
      <ul aria-label={label} className={ROW}>
        {items.map((item) => (
          <li
            key={item.id}
            className={`${ROW} border-ink flex items-center gap-x-2.5 border-t-2 border-dotted py-2 first:border-t-0 min-[720px]:min-h-11.5 min-[720px]:gap-x-3 min-[720px]:py-1.5 ${selection?.chosen.has(item.id) ? "bg-tile marked" : ""}`}
          >
            {selection && (
              <div className={boxes}>
                <Box
                  label={`Choose ${nameOf(item)}`}
                  checked={selection.chosen.has(item.id)}
                  onChange={() => selection.toggle(item.id)}
                />
              </div>
            )}
            {picture?.(item)}
            <div className="min-w-0 max-[719px]:grow">
              {name(item)}
              <p className="min-[720px]:hidden">{summary(item)}</p>
            </div>
            {columns.map(({ title: column, end, value }) => (
              <div
                key={column}
                className={`whitespace-nowrap max-[719px]:hidden ${end ? "text-right tabular-nums" : ""}`}
              >
                <span className="sr-only">{column}: </span>
                {value(item)}
              </div>
            ))}
            {actions && (
              <div
                className={`flex justify-end gap-1.5 ${selection?.picking ? "max-[719px]:hidden" : ""}`}
              >
                {actions(item)}
              </div>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

interface BoxProps {
  label: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
}

/** The label makes the currentTarget larger than the box. */
function Box({ label, checked, onChange }: BoxProps): VNode {
  return (
    <label className="-m-1.5 grid size-8 place-items-center pointer-coarse:-m-2.5 pointer-coarse:size-10">
      <input
        type="checkbox"
        aria-label={label}
        checked={checked}
        onChange={({ currentTarget }) => onChange(currentTarget.checked)}
        className="box"
      />
    </label>
  );
}
