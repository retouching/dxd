import { type KeyboardEvent, type ReactElement, type ReactNode, useRef } from "react";

interface Tab<Name extends string> {
  name: Name;
  label: string;
  content: ReactNode;
}

interface TabsProps<Name extends string> {
  label: string;
  tabs: readonly Tab<Name>[];
  selected: Name;
  onSelect: (name: Name) => void;
}

export function Tabs<Name extends string>({
  label,
  tabs,
  selected,
  onSelect,
}: TabsProps<Name>): ReactElement {
  const list = useRef<HTMLDivElement>(null);

  function move(event: KeyboardEvent): void {
    const current = tabs.findIndex((tab) => tab.name === selected);
    const target = {
      ArrowRight: current + 1,
      ArrowLeft: current - 1,
      Home: 0,
      End: tabs.length - 1,
    }[event.key];
    if (target === undefined) {
      return;
    }
    event.preventDefault();
    const index = (target + tabs.length) % tabs.length;
    const next = tabs[index];
    if (next) {
      onSelect(next.name);
      list.current?.querySelectorAll<HTMLElement>("[role=tab]")[index]?.focus();
    }
  }

  return (
    <>
      <div
        ref={list}
        role="tablist"
        aria-label={label}
        onKeyDown={move}
        className="border-ink flex gap-1 border-b-2 px-4 pt-4 min-[480px]:px-5 min-[480px]:pt-5"
      >
        {tabs.map(({ name, label: text }) => (
          <button
            key={name}
            type="button"
            role="tab"
            id={`tab-${name}`}
            aria-selected={name === selected}
            aria-controls={`panel-${name}`}
            tabIndex={name === selected ? 0 : -1}
            onClick={() => onSelect(name)}
            className="pixel-14 aria-selected:marked border-ink bg-tile hover:bg-accent-light aria-selected:border-b-paper aria-selected:bg-paper -mb-0.5 min-h-10 border-2 px-4 font-bold"
          >
            {text}
          </button>
        ))}
      </div>
      {tabs.map(({ name, content }) => (
        <div
          key={name}
          role="tabpanel"
          id={`panel-${name}`}
          aria-labelledby={`tab-${name}`}
          hidden={name !== selected}
          className="p-4 min-[480px]:p-5"
        >
          {content}
        </div>
      ))}
    </>
  );
}
