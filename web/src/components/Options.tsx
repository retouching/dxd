import { type ReactElement, type Ref, useId } from "react";
import arrow from "@/assets/images/arrow.svg";
import { Switch } from "@/components/Switch";
import { durations, formatDuration } from "@/upload/format";
import { describeOptions, PASSWORD_LENGTH } from "@/upload/options";
import type { Limits, UploadOptions } from "@/upload/types";

interface OptionsProps {
  open: boolean;
  onToggle: () => void;
  limits: Limits;
  options: UploadOptions;
  onChange: (options: UploadOptions) => void;
  /** The person pressed Enter in the password. */
  onSubmit: () => void;
  /** Files wait because the password is too short. */
  refused: boolean;
  password: Ref<HTMLInputElement>;
}

const SETTING =
  "grid gap-x-3 gap-y-1 min-[360px]:max-[520px]:flex min-[360px]:max-[520px]:items-center min-[360px]:max-[520px]:justify-between";

/** What applies to the next files. The button always says it, since a file is sent as soon as it is chosen. */
export function Options({
  open,
  onToggle,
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
    <div>
      <button
        type="button"
        aria-expanded={open}
        aria-controls={`${id}-settings`}
        onClick={onToggle}
        className="border-ink bevel bg-tile hover:bg-accent-light group flex min-h-11 w-full items-center gap-3 border-2 px-3 py-1 text-start [--bevel-dark:var(--color-tile-dark)] [--bevel-light:var(--color-paper)]"
      >
        <b>Options</b>
        <span className="grow">{describeOptions(options)}</span>
        <img src={arrow} alt="" className="shrink-0 group-aria-expanded:rotate-180" />
      </button>
      <form
        id={`${id}-settings`}
        hidden={!open}
        onSubmit={(event) => {
          event.preventDefault();
          onSubmit();
        }}
        className="border-ink grid justify-between gap-x-3 gap-y-3 border-2 border-t-0 p-3 max-[520px]:justify-stretch min-[520px]:grid-cols-[repeat(3,round(down,(100%-1.5rem)/3,4px))]"
      >
        <Switch
          label="Who can open"
          choices={[
            { value: "public", label: "Public" },
            { value: "private", label: "Private" },
          ]}
          value={options.visibility}
          onChange={(visibility) => set({ visibility })}
          className={SETTING}
        />
        <div className={SETTING}>
          <label htmlFor={`${id}-duration`} className="font-bold">
            Keep for
          </label>
          <select
            id={`${id}-duration`}
            value={options.duration}
            onChange={(event) => set({ duration: Number(event.target.value) })}
            className="pixel-16 field arrow w-full shrink-0 pl-3 min-[360px]:max-[520px]:w-40"
          >
            {durations(limits.min_duration, limits.max_duration).map((duration) => (
              <option key={duration} value={duration}>
                {formatDuration(duration)}
              </option>
            ))}
          </select>
        </div>
        <Switch
          label="Metadata"
          choices={[
            { value: false, label: "Keep" },
            { value: true, label: "Remove" },
          ]}
          value={options.removeMetadata}
          onChange={(removeMetadata) => set({ removeMetadata })}
          className={SETTING}
        />

        {options.visibility === "private" && (
          <div className="col-span-full grid gap-1">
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
              className="pixel-16 field w-full px-3"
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
        <div className="col-span-full text-pretty">
          <p>
            {options.visibility === "public"
              ? "Public: anyone with the link can open the file."
              : "Private: the password hides all but the name, type, size and dates."}
          </p>
          <p>Metadata: location, dates, device and author of images, videos and sounds.</p>
        </div>
      </form>
    </div>
  );
}
