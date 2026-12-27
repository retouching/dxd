import { isTemporary } from "@/api/errors";

const PAUSES = [1, 2, 4, 8, 15, 30]; // seconds
const LONGEST_PAUSE = 60;

function pause(seconds: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    signal.throwIfAborted();
    const stop = (): void => {
      clearTimeout(timer);
      reject(signal.reason);
    };
    const timer = setTimeout(() => {
      signal.removeEventListener("abort", stop);
      resolve();
    }, seconds * 1000);
    signal.addEventListener("abort", stop, { once: true });
  });
}

/** Repeats an action for about a minute while the connection or the server is down. */
export async function retry<T>(action: () => Promise<T>, signal: AbortSignal): Promise<T> {
  for (const seconds of PAUSES) {
    try {
      return await action();
    } catch (error) {
      if (!isTemporary(error) || (error.retryAfter ?? 0) > LONGEST_PAUSE) {
        throw error;
      }
      await pause(error.retryAfter ?? seconds, signal);
    }
  }
  return action();
}
