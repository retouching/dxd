import { type ReactElement, useEffect, useEffectEvent, useState } from "react";
import { SEARCH } from "@/components/panel/look";

const PAUSE = 300; // milliseconds without typing before a request

interface SearchFieldProps {
  label: string;
  value: string;
  onSearch: (value: string) => void;
}

/** Searches while people type. */
export function SearchField({ label, value, onSearch }: SearchFieldProps): ReactElement {
  const [text, setText] = useState(value);
  const [known, setKnown] = useState(value);
  if (value !== known) {
    setKnown(value); // the address changed, for example with the back button
    if (value !== text.trim()) {
      setText(value);
    }
  }
  const search = useEffectEvent(() => onSearch(text.trim()));
  const waiting = text.trim() !== value;
  useEffect(() => {
    if (!waiting || text === "") {
      return;
    }
    const timer = setTimeout(search, PAUSE);
    return () => clearTimeout(timer);
  }, [waiting, text]);

  return (
    <input
      type="search"
      aria-label={label}
      placeholder={label}
      maxLength={100}
      value={text}
      onChange={({ target }) => {
        setText(target.value);
        if (target.value === "") {
          onSearch("");
        }
      }}
      className={SEARCH}
    />
  );
}
