import { type ComponentProps, type ReactElement, type Ref, useId } from "react";
import { durations, formatDuration } from "@/upload/format";
import { PASSWORD_LENGTH } from "@/upload/options";
import type { Limits, UploadOptions, Visibility } from "@/upload/types";

interface OptionsProps {
  limits: Limits;
  options: UploadOptions;
  onChange: (options: UploadOptions) => void;
  /** The person pressed Enter in the password. */
  onSubmit: () => void;
  /** Files wait because the password is too short. */
  refused: boolean;
  password: Ref<HTMLInputElement>;
}

export function Options({
  limits,
  options,
  onChange,
  onSubmit,
  refused,
  password,
}: OptionsProps): ReactElement {
  const id = useId();
  const set = (change: Partial<UploadOptions>): void => onChange({ ...options, ...change });

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        onSubmit();
      }}
      className="grid gap-5"
    >
      <fieldset className="grid gap-3">
        <legend className="mb-2 font-bold">Who can open the files</legend>
        <VisibilityChoice
          value="public"
          options={options}
          set={set}
          label="Public"
          hint="Anyone with the link can open them."
        />
        <VisibilityChoice
          value="private"
          options={options}
          set={set}
          label="Private"
          hint="The link asks for a password. The name, type, size and dates stay visible."
        />
        {options.visibility === "private" && (
          <div className="grid gap-1 pl-7">
            <label htmlFor={`${id}-password`} className="font-bold">
              Password
            </label>
            <input
              ref={password}
              id={`${id}-password`}
              type="password"
              autoComplete="new-password"
              value={options.password}
              onChange={(event) => set({ password: event.target.value })}
              aria-describedby={`${id}-rule`}
              aria-invalid={refused}
              className="pixel-16 border-ink aria-invalid:border-alert h-11 w-full border-2 bg-white px-3"
            />
            <p
              id={`${id}-rule`}
              role={refused ? "alert" : undefined}
              className={refused ? "text-alert font-bold" : undefined}
            >
              {refused
                ? `Choose a password with at least ${PASSWORD_LENGTH} characters.`
                : `At least ${PASSWORD_LENGTH} characters.`}
            </p>
          </div>
        )}
      </fieldset>

      <div className="grid gap-2">
        <label htmlFor={`${id}-duration`} className="font-bold">
          Keep the files for
        </label>
        <select
          id={`${id}-duration`}
          value={options.duration}
          onChange={(event) => set({ duration: Number(event.target.value) })}
          className="pixel-16 border-ink arrow h-11 w-full border-2 bg-white px-3 min-[480px]:w-48"
        >
          {durations(limits.min_duration, limits.max_duration).map((duration) => (
            <option key={duration} value={duration}>
              {formatDuration(duration)}
            </option>
          ))}
        </select>
      </div>

      <Choice
        type="checkbox"
        checked={options.removeMetadata}
        onChange={(event) => set({ removeMetadata: event.target.checked })}
        label="Remove metadata"
        hint="Takes the location, dates, device and author out of images, videos and audio files."
      />
    </form>
  );
}

interface VisibilityChoiceProps {
  value: Visibility;
  options: UploadOptions;
  set: (change: Partial<UploadOptions>) => void;
  label: string;
  hint: string;
}

function VisibilityChoice({
  value,
  options,
  set,
  label,
  hint,
}: VisibilityChoiceProps): ReactElement {
  return (
    <Choice
      type="radio"
      name="visibility"
      value={value}
      checked={options.visibility === value}
      onChange={() => set({ visibility: value })}
      label={label}
      hint={hint}
    />
  );
}

interface ChoiceProps extends Omit<ComponentProps<"input">, "className" | "type"> {
  type: "checkbox" | "radio";
  label: string;
  hint: string;
}

/** A box or a button to select, with its explanation. All of it can be clicked. */
function Choice({ label, hint, ...input }: ChoiceProps): ReactElement {
  return (
    <label className="has-focus-visible:focused grid min-h-11 grid-cols-[1rem_1fr] gap-x-3">
      <input
        {...input}
        className="tick mt-0.5 size-4 focus-visible:shadow-none focus-visible:outline-none"
      />
      <span>
        <span className="block font-bold">{label}</span>
        <span className="block">{hint}</span>
      </span>
    </label>
  );
}
