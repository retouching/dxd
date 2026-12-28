import type { ComponentChildren, VNode } from "preact";

// What a page that explains an API is made of.

export function Title({ children }: { children: string }): VNode {
  return <h2 className="border-ink mt-2 border-t-2 border-dotted pt-3 font-bold">{children}</h2>;
}

/** One of the steps of a title. */
export function Step({ children }: { children: string }): VNode {
  return <h3 className="mt-2 font-bold">{children}</h3>;
}

export function Code({ children }: { children: string }): VNode {
  return (
    <code translate={false} className="pixel-14 bg-tile box-decoration-clone px-1">
      {children}
    </code>
  );
}

interface TermProps {
  name: string;
  /** What comes after the name, such as the status of an error. */
  note?: number;
  children: ComponentChildren;
}

export function Term({ name, note, children }: TermProps): VNode {
  return (
    <div>
      <dt translate={false}>
        <b>{name}</b> {note}
      </dt>
      <dd>{children}</dd>
    </div>
  );
}
