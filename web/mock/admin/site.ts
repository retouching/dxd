import { seconds } from "../answer";

export interface MockBlock {
  id: string;
  range: string;
  until: number | null;
  created_at?: number;
}

/** What admins can change on the site. */
export interface MockSiteOptions {
  blocks?: readonly MockBlock[];
}

/** The state of the site, next to its accounts and its files. */
export class MockSite {
  blocks: readonly MockBlock[];
  #count = 0;

  constructor({ blocks = [] }: MockSiteOptions) {
    this.blocks = blocks;
  }

  /** Blocks a range. The end of a range that is already blocked changes. */
  block(range: string, until: number | null): MockBlock {
    this.#count += 1;
    const before = this.blocks.find((other) => other.range === range);
    const block = { id: `block-${this.#count}`, created_at: seconds(), ...before, range, until };
    this.blocks = [block, ...this.blocks.filter((other) => other !== before)];
    return block;
  }

  unblock(id: string): boolean {
    const before = this.blocks.length;
    this.blocks = this.blocks.filter((block) => block.id !== id);
    return this.blocks.length < before;
  }
}
