const CURVE = { name: "ECDSA", namedCurve: "P-256" } as const;
const SIGNATURE = { name: "ECDSA", hash: "SHA-256" } as const;

/** The key of a session. Nothing can read its private half, not even this page. */
export function createProofKey(): Promise<CryptoKeyPair> {
  return crypto.subtle.generateKey(CURVE, false, ["sign", "verify"]);
}

function base64url(bytes: Uint8Array): string {
  return btoa(String.fromCharCode(...bytes))
    .replaceAll("+", "-")
    .replaceAll("/", "_")
    .replaceAll("=", "");
}

function encode(part: unknown): string {
  return base64url(new TextEncoder().encode(JSON.stringify(part)));
}

/** A DPoP proof (RFC 9449): it shows that a POST on this address comes from the browser with this key. */
export async function prove(
  { publicKey, privateKey }: CryptoKeyPair,
  url: string,
): Promise<string> {
  const { kty, crv, x, y } = await crypto.subtle.exportKey("jwk", publicKey);
  const header = { typ: "dpop+jwt", alg: "ES256", jwk: { kty, crv, x, y } };
  const claims = {
    jti: crypto.randomUUID(),
    htm: "POST",
    htu: new URL(url, window.location.href).href,
    iat: Math.floor(Date.now() / 1000),
  };
  const content = `${encode(header)}.${encode(claims)}`;
  const signature = await crypto.subtle.sign(
    SIGNATURE,
    privateKey,
    new TextEncoder().encode(content),
  );
  return `${content}.${base64url(new Uint8Array(signature))}`;
}
