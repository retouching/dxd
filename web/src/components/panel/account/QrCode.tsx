import type { VNode } from "preact";
import { useMemo } from "preact/hooks";
import { qrCode } from "@/account/qr";

const MARGIN = 4; // modules around the code, which a reader needs

/** A QR code, three pixels per module. */
export function QrCode({ text, label }: { text: string; label: string }): VNode {
  const { size, path } = useMemo(() => {
    const code = qrCode(text);
    return {
      size: code.length + 2 * MARGIN,
      path: code
        .flatMap((row, y) =>
          row.map((dark, x) => (dark ? `M${x + MARGIN} ${y + MARGIN}h1v1h-1z` : "")),
        )
        .join(""),
    };
  }, [text]);
  return (
    <svg
      role="img"
      aria-label={label}
      width={3 * size}
      height={3 * size}
      viewBox={`0 0 ${size} ${size}`}
      shape-rendering="crispEdges"
      className="border-ink justify-self-center border-2 bg-white forced-color-adjust-none"
    >
      <path d={path} fill="#000" />
    </svg>
  );
}
