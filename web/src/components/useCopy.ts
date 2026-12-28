import { useEffect, useState } from "preact/hooks";

interface Copy {
  /** What the last copy did, for a moment. */
  result: "copied" | "refused" | undefined;
  copy: () => Promise<void>;
}

export function useCopy(value: string): Copy {
  const [result, setResult] = useState<Copy["result"]>();
  useEffect(() => {
    if (!result) {
      return;
    }
    const timer = setTimeout(() => setResult(undefined), 2000);
    return () => clearTimeout(timer);
  }, [result]);

  return {
    result,
    copy: async () => {
      try {
        await navigator.clipboard.writeText(value);
        setResult("copied");
      } catch {
        setResult("refused"); // the browser can refuse access to the clipboard
      }
    },
  };
}
