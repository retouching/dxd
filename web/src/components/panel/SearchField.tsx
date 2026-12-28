import type { VNode } from "preact";
import { useEffect, useState } from "preact/hooks";
import { SEARCH } from "@/components/panel/look";
import { useLatest } from "@/library/useLatest";

const PAUSE = 300; // milliseconds without typing before a request

interface SearchFieldProps {
  label: string;
  value: string;
  onSearch: (value: string) => void;
}

/** Searches while people type. */
export function SearchField({ label, value, onSearch }: SearchFieldProps): VNode {
  const [text, setText] = useState(value);
  const [known, setKnown] = useState(value);
  if (value !== known) {
    setKnown(value); // the address changed, for example with the back button
    if (value !== text.trim()) {
      setText(value);
    }
  }
  const search = useLatest(() => onSearch(text.trim()));
  const waiting = text.trim() !== value;
  useEffect(() => {
    if (!waiting || text === "") {
      return;
    }
    const timer = setTimeout(search, PAUSE);
    return () => clearTimeout(timer);
  }, [waiting, text, search]);

  return (
    <input
      type="search"
      aria-label={label}
      placeholder={label}
      maxLength={100}
      value={text}
      onInput={({ currentTarget }) => {
        setText(currentTarget.value);
        if (currentTarget.value === "") {
          onSearch("");
        }
      }}
      className={SEARCH}
    />
  );
}
