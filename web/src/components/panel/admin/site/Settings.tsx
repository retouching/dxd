import type { ComponentChildren, VNode } from "preact";
import { useState } from "preact/hooks";
import type { Refusals } from "@/account/password";
import {
  MOST_ANONYMOUS_DAYS,
  readSettings,
  readTypes,
  TYPES_MISTAKE,
  type TypedSettings,
  writeSettings,
} from "@/admin/settings";
import type { SiteControls, SiteSettings } from "@/admin/site";
import { BadgesField } from "@/components/form/BadgesField";
import { Check } from "@/components/form/Check";
import { Field } from "@/components/form/Field";
import { SelectField } from "@/components/form/SelectField";
import { SizeField } from "@/components/form/SizeField";
import { Loaded } from "@/components/panel/ListView";
import { PageForm } from "@/components/panel/PageForm";
import { PageHead } from "@/components/panel/PageHead";
import { usePanel } from "@/components/panel/panelContext";
import { useLoad } from "@/library/useLoad";

const REGISTRATION = [
  { value: "disabled", label: "Closed" },
  { value: "invite", label: "With an invite" },
  { value: "open", label: "Open to everyone" },
] as const;

/** What an admin decides for the whole site. */
export function Settings({ site }: { site: SiteControls }): VNode {
  return (
    <>
      <PageHead title="Settings" />
      <Loaded load={useLoad(site.settings)}>
        {(settings) => <SettingsForm site={site} settings={settings} />}
      </Loaded>
    </>
  );
}

interface SettingsFormProps {
  site: SiteControls;
  settings: SiteSettings;
}

function SettingsForm({ site, settings }: SettingsFormProps): VNode {
  const { refresh, say } = usePanel();
  const [saved, setSaved] = useState(settings);
  const [typed, setTyped] = useState(() => writeSettings(settings));
  const { changes, mistakes } = readSettings(typed, saved);
  return (
    <PageForm
      values={typed}
      check={() => mistakes}
      changed={Object.keys({ ...changes, ...mistakes }).length > 0}
      save={async () => {
        const next = await site.changeSettings(changes);
        setSaved(next);
        setTyped(writeSettings(next));
        refresh();
        say("The settings are saved.");
      }}
    >
      {(refusals) => (
        <Fields
          value={typed}
          refusals={refusals}
          onChange={(change) => setTyped((previous) => ({ ...previous, ...change }))}
        />
      )}
    </PageForm>
  );
}

interface FieldsProps {
  value: TypedSettings;
  refusals: Refusals<TypedSettings>;
  onChange: (change: Partial<TypedSettings>) => void;
}

function Fields(props: FieldsProps): VNode {
  const { value, refusals, onChange } = props;
  return (
    <div className="grid gap-5 pb-3.5">
      <Group title="Accounts">
        <SelectField
          label="Registration"
          choices={REGISTRATION}
          value={value.registration_mode}
          onChange={(registration_mode) => onChange({ registration_mode })}
        />
      </Group>
      <Group
        title="Uploads without an account"
        check={
          <Check
            label="People can upload without an account"
            checked={value.anonymous_uploads}
            onChange={(anonymous_uploads) => onChange({ anonymous_uploads })}
          />
        }
      >
        <Size {...props} name="anonymous_max_size" label="Largest file" />
        <Whole
          {...props}
          name="anonymous_max_duration"
          label="Longest duration"
          hint={`In days, ${MOST_ANONYMOUS_DAYS} at most`}
        />
        <Size {...props} name="anonymous_storage" label="Storage of all these files" />
        <Whole
          {...props}
          name="anonymous_upload_limit"
          label="Uploads per hour"
          hint="From one address"
        />
      </Group>
      <Group
        title="Users"
        check={
          <Check
            label="Users can keep permanent files"
            checked={value.user_permanent_files}
            onChange={(user_permanent_files) => onChange({ user_permanent_files })}
          />
        }
      >
        <Size {...props} name="user_max_size" label="Largest file" />
        <Whole {...props} name="user_max_duration" label="Longest duration" hint="In days" />
        <Size {...props} name="user_storage" label="Storage of each user" />
      </Group>
      <Group title="Admins">
        <Size {...props} name="admin_max_size" label="Largest file" />
        <Whole {...props} name="admin_max_duration" label="Longest duration" hint="In days" />
      </Group>
      <Group title="The whole site">
        <Size {...props} name="total_storage" label="Storage of the site" />
        <div className="min-[720px]:col-span-2">
          <BadgesField
            label="Files that nobody can upload"
            name="blocked_types"
            hint="Type an extension such as exe, or a type such as image/png, then Enter or a comma. Press one to remove it."
            placeholder="Add a type"
            read={readTypes}
            mistake={TYPES_MISTAKE}
            value={value.blocked_types}
            onChange={(blocked_types) => onChange({ blocked_types })}
            refusal={refusals.blocked_types}
          />
        </div>
      </Group>
    </div>
  );
}

interface GroupProps {
  title: string;
  /** A box that says whether the group can do something, above its fields. */
  check?: ComponentChildren;
  children: ComponentChildren;
}

function Group({ title, check, children }: GroupProps): VNode {
  return (
    <fieldset className="border-ink min-w-0 border-t-2 border-dotted pt-3 first:border-t-0 first:pt-0">
      <legend className="float-left mb-2 w-full font-bold">{title}</legend>
      <div className="clear-both grid gap-x-5 gap-y-3 min-[720px]:grid-cols-2">
        {check && <div className="min-[720px]:col-span-2">{check}</div>}
        {children}
      </div>
    </fieldset>
  );
}

type NameOf<Value> = {
  [Name in keyof TypedSettings]: TypedSettings[Name] extends Value ? Name : never;
}[keyof TypedSettings];

interface NumberProps<Name> extends FieldsProps {
  name: Name;
  label: string;
}

function Size({
  value,
  refusals,
  onChange,
  name,
  label,
}: NumberProps<NameOf<TypedSettings["user_max_size"]>>): VNode {
  return (
    <SizeField
      label={label}
      name={name}
      empty="no limit"
      value={value[name]}
      onChange={(size) => onChange({ [name]: size })}
      refusal={refusals[name]}
    />
  );
}

interface WholeProps
  extends NumberProps<
    "anonymous_max_duration" | "user_max_duration" | "admin_max_duration" | "anonymous_upload_limit"
  > {
  hint: string;
}

function Whole({ value, refusals, onChange, name, label, hint }: WholeProps): VNode {
  return (
    <Field
      label={label}
      name={name}
      inputMode="numeric"
      hint={hint}
      value={value[name]}
      onChange={(number) => onChange({ [name]: number })}
      refusal={refusals[name]}
    />
  );
}
