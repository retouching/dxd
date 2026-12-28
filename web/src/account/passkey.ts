import { Fields } from "@/api/fields";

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

function readCredential(value: unknown): PublicKeyCredentialDescriptorJSON {
  const credential = new Fields(value);
  return { id: credential.text("id"), type: credential.text("type") };
}

/** Makes a passkey for the account of these options, and returns what the server keeps of it. */
export async function createPasskey(
  options: Fields,
): Promise<ReturnType<PublicKeyCredential["toJSON"]>> {
  const [site, user] = [options.object("rp"), options.object("user")];
  const selection = options.object("authenticatorSelection");
  const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON({
    challenge: options.text("challenge"),
    rp: { id: site.text("id"), name: site.text("name") },
    user: { id: user.text("id"), name: user.text("name"), displayName: user.text("displayName") },
    pubKeyCredParams: options.list("pubKeyCredParams").map((value) => {
      const algorithm = new Fields(value);
      return { type: algorithm.choice("type", ["public-key"]), alg: algorithm.number("alg") };
    }),
    timeout: options.number("timeout"),
    authenticatorSelection: {
      requireResidentKey: true,
      residentKey: selection.choice("residentKey", ["required", "preferred", "discouraged"]),
      userVerification: selection.choice("userVerification", [
        "required",
        "preferred",
        "discouraged",
      ]),
    },
    ...(options.has("excludeCredentials") && {
      excludeCredentials: options.list("excludeCredentials").map(readCredential),
    }),
  });
  let credential: Credential | null;
  try {
    credential = await navigator.credentials.create({ publicKey });
  } catch (error) {
    if (error instanceof DOMException && error.name === "InvalidStateError") {
      throw new Error("This device already has a passkey for your account.");
    }
    credential = null; // the person closed the window of the browser, or waited too long
  }
  if (!(credential instanceof PublicKeyCredential)) {
    throw new Error("No passkey was made. Try again.");
  }
  return credential.toJSON();
}
