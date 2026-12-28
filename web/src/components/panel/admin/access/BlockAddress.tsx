import type { VNode } from "preact";
import { useState } from "preact/hooks";
import { RANGE_MISTAKE, type SiteAccess } from "@/admin/access";
import { Field } from "@/components/form/Field";
import { DurationField } from "@/components/panel/admin/DurationField";
import { FormDialog } from "@/components/panel/FormDialog";

const WEEK = 604_800;

/** The characters of IPv4 and IPv6. The server checks the rest. */
const ADDRESS = /^[\da-f.:]+(\/\d{1,3})?$/i;

interface BlockAddressProps {
  block: SiteAccess["block"];
  onClose: () => void;
}

export function BlockAddress({ block, onClose }: BlockAddressProps): VNode {
  const [values, setValues] = useState<{ range: string; duration: number | null }>({
    range: "",
    duration: WEEK,
  });
  return (
    <FormDialog
      title="Block an address"
      text={<p>People there cannot upload without an account.</p>}
      values={values}
      check={({ range }) => (ADDRESS.test(range.trim()) ? {} : { range: RANGE_MISTAKE })}
      send={({ range, duration }) => block(range.trim(), duration)}
      texts={{ button: "Block", running: "Blocking…", failure: "The address is not blocked." }}
      onClose={onClose}
    >
      {(refusals) => (
        <>
          <Field
            label="Address or range"
            name="range"
            autoComplete="off"
            hint="Such as 192.0.2.0/24"
            value={values.range}
            onChange={(range) => setValues({ ...values, range })}
            refusal={refusals.range}
          />
          <DurationField
            value={values.duration}
            onChange={(duration) => setValues({ ...values, duration })}
          />
        </>
      )}
    </FormDialog>
  );
}
