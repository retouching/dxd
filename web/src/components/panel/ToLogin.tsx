import { useEffect } from "preact/hooks";
import { useToLogin } from "@/components/panel/useToLogin";

/** Takes the place of a page of the panel when nobody is logged in. */
export function ToLogin(): null {
  const toLogin = useToLogin();
  useEffect(toLogin, [toLogin]);
  return null;
}
