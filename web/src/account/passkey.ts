import type { Fields } from "@/api/fields";

/** Whether this browser can log in with a passkey. */
export function hasPasskeys(): boolean {
  return (
    "PublicKeyCredential" in window &&
    typeof PublicKeyCredential.parseRequestOptionsFromJSON === "function"
  );
}

/** Asks the browser for a passkey of this site, and returns its answer to the challenge of the server. */
export async function askPasskey(
  options: Fields,
): Promise<ReturnType<PublicKeyCredential["toJSON"]>> {
  const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON({
    challenge: options.text("challenge"),
    rpId: options.text("rpId"),
    timeout: options.number("timeout"),
    userVerification: options.text("userVerification"),
  });
  let credential: Credential | null;
  try {
    credential = await navigator.credentials.get({ publicKey });
  } catch {
    credential = null; // the person closed the window of the browser, or waited too long
  }
  if (!(credential instanceof PublicKeyCredential)) {
    throw new Error("No passkey was used. Try again, or enter your password.");
  }
  return credential.toJSON();
}
