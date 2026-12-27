/** What keeps somebody logged in after the page closes. */
export interface SavedSession {
  /** The refresh token only works with this key. */
  proofKey: CryptoKeyPair;
  refreshToken: string;
}

export interface SessionStore {
  read: () => Promise<SavedSession | null>;
  write: (session: SavedSession) => Promise<void>;
  clear: () => Promise<void>;
}

const DATABASE = "dxd";
const TABLE = "session";
const RECORD = "current";

/** The form of a session in IndexedDB. The browser stores the keys without showing them. */
interface SealedSession {
  proofKey: CryptoKeyPair;
  sealKey: CryptoKey;
  iv: Uint8Array<ArrayBuffer>;
  sealed: ArrayBuffer;
}

function isSealedSession(record: unknown): record is SealedSession {
  const read = (value: unknown, name: string): unknown => Reflect.get(Object(value), name);
  const pair = read(record, "proofKey");
  return (
    read(pair, "publicKey") instanceof CryptoKey &&
    read(pair, "privateKey") instanceof CryptoKey &&
    read(record, "sealKey") instanceof CryptoKey &&
    read(record, "iv") instanceof Uint8Array &&
    read(record, "sealed") instanceof ArrayBuffer
  );
}

function finish<T>(request: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    request.addEventListener("success", () => resolve(request.result));
    request.addEventListener("error", () => reject(request.error));
  });
}

async function run<T>(
  mode: IDBTransactionMode,
  action: (table: IDBObjectStore) => IDBRequest<T>,
): Promise<T> {
  const opening = indexedDB.open(DATABASE, 1);
  opening.addEventListener("upgradeneeded", () => opening.result.createObjectStore(TABLE));
  const database = await finish(opening);
  try {
    return await finish(action(database.transaction(TABLE, mode).objectStore(TABLE)));
  } finally {
    database.close();
  }
}

/** Keeps the session in IndexedDB. The refresh token is encrypted with a key that cannot leave the browser. */
export const browserStore: SessionStore = {
  read: async () => {
    const record: unknown = await run("readonly", (table) => table.get(RECORD));
    if (!isSealedSession(record)) {
      return null;
    }
    const { proofKey, sealKey, iv, sealed } = record;
    const token = await crypto.subtle.decrypt({ name: "AES-GCM", iv }, sealKey, sealed);
    return { proofKey, refreshToken: new TextDecoder().decode(token) };
  },

  write: async ({ proofKey, refreshToken }) => {
    const sealKey = await crypto.subtle.generateKey({ name: "AES-GCM", length: 256 }, false, [
      "encrypt",
      "decrypt",
    ]);
    const iv = crypto.getRandomValues(new Uint8Array(12));
    const token = new TextEncoder().encode(refreshToken);
    const sealed = await crypto.subtle.encrypt({ name: "AES-GCM", iv }, sealKey, token);
    const session: SealedSession = { proofKey, sealKey, iv, sealed };
    await run("readwrite", (table) => table.put(session, RECORD));
  },

  clear: async () => {
    await run("readwrite", (table) => table.delete(RECORD));
  },
};
