import type { ReactElement } from "react";
import { Field } from "@/components/form/Field";

interface SizeFieldProps {
  label: string;
  name: string;
  /** What an empty field means, such as "no limit". */
  empty: string;
  value: string;
  onChange: (value: string) => void;
  refusal?: string | undefined;
}

/** A size such as "5 GB", or nothing. */
export function SizeField({ empty, ...field }: SizeFieldProps): ReactElement {
  return <Field {...field} optional hint={`Such as 5 GB. Empty: ${empty}`} />;
}
