import type { ComponentChildren, VNode } from "preact";
import { useId, useRef, useState } from "preact/hooks";
import { Icon } from "@/components/Icon";

interface Badges {
  chosen: readonly string[];
  /** What somebody typed, and that is not a badge yet. */
  text: string;
}

interface BadgesFieldProps {
  label: string;
  name: string;
  /** What to type, above the field. */
  hint: ComponentChildren;
  /** What the field asks for when its text is empty. */
  placeholder: string;
  value: Badges;
  onChange: (value: Badges) => void;
  /** Reads the items of a text with spaces or commas between them. A mistake gives nothing. */
  read: (text: string) => readonly string[] | undefined;
  /** What to say when `read` gives nothing. */
  mistake: string;
  refusal?: string | undefined;
}

/** A list of short texts. People type to add one, and press one to remove it. */
export function BadgesField({
  label,
  name,
  hint,
  placeholder,
  value: { chosen, text },
  onChange,
  read,
  mistake,
  refusal,
}: BadgesFieldProps): VNode {
  const id = useId();
  const [hintId, problemId] = [`${id}-hint`, `${id}-problem`];
  const input = useRef<HTMLInputElement>(null);
  const [wrong, setWrong] = useState(false);
  const [said, setSaid] = useState("");
  const problem = wrong ? mistake : refusal;

  function add(typed: string): void {
    const items = read(typed);
    setWrong(items === undefined);
    if (!items) {
      onChange({ chosen, text: typed });
      return;
    }
    const added = items.filter((item) => !chosen.includes(item));
    onChange({ chosen: [...chosen, ...added], text: "" });
    if (added.length > 0) {
      setSaid(`Added: ${added.join(", ")}`);
    }
  }

  function remove(item: string): void {
    onChange({ chosen: chosen.filter((other) => other !== item), text });
    setSaid(`Removed: ${item}`);
  }

  return (
    <div className="grid gap-1">
      <label htmlFor={id} className="font-bold">
        {label}
      </label>
      <p id={hintId} className="text-pretty">
        {hint}
      </p>
      <div className="field flex h-auto! flex-wrap gap-1.5 p-2 has-aria-invalid:[--field-edge:var(--color-alert)]">
        <ul aria-label={label} className="contents">
          {chosen.map((item) => (
            <li key={item} className="max-w-full">
              <button
                type="button"
                aria-label={`Remove ${item}`}
                title={`Remove ${item}`}
                onClick={({ currentTarget }) => {
                  const row = currentTarget.parentElement;
                  const next = row?.nextElementSibling ?? row?.previousElementSibling;
                  (next?.querySelector("button") ?? input.current)?.focus();
                  remove(item);
                }}
                className="border-ink bg-tile hover:bg-tile-dark flex min-h-8 max-w-full items-center gap-2 border-2 px-2 text-left pointer-coarse:min-h-10"
              >
                <span className="min-w-0 wrap-anywhere">{item}</span>
                <Icon name="cross" />
              </button>
            </li>
          ))}
        </ul>
        <input
          ref={input}
          id={id}
          name={name}
          autoCapitalize="none"
          autoComplete="off"
          enterKeyHint="done"
          spellcheck={false}
          placeholder={placeholder}
          value={text}
          onInput={({ currentTarget }) => {
            if (/[\s,]/.test(currentTarget.value)) {
              add(currentTarget.value);
            } else {
              setWrong(false);
              onChange({ chosen, text: currentTarget.value });
            }
          }}
          onBlur={() => add(text)}
          onKeyDown={(event) => {
            const last = chosen.at(-1);
            if (event.key === "Enter") {
              event.preventDefault(); // it adds the text, and does not send the form
              add(text);
            } else if (event.key === "Backspace" && text === "" && !event.repeat && last) {
              remove(last);
            }
          }}
          aria-invalid={problem !== undefined}
          aria-describedby={[hintId, problem && problemId].filter(Boolean).join(" ")}
          className="pixel-16 min-h-8 min-w-40 flex-1 px-1 outline-none focus-visible:shadow-none pointer-coarse:min-h-10"
        />
      </div>
      <p id={problemId} role="alert" className="text-alert font-bold empty:hidden">
        {problem}
      </p>
      <p role="status" className="sr-only">
        {said}
      </p>
    </div>
  );
}
