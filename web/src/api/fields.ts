/** The server and this page do not have the same version. */
export class UnknownAnswerError extends Error {
  constructor() {
    super("This page does not understand the server. Reload it.");
    this.name = "UnknownAnswerError";
  }
}

/** Reads the fields of a JSON object, and refuses the ones that do not have the expected type. */
export class Fields {
  readonly #object: object;

  constructor(value: unknown) {
    if (typeof value !== "object" || value === null) {
      throw new UnknownAnswerError();
    }
    this.#object = value;
  }

  #read(name: string): unknown {
    return Reflect.get(this.#object, name);
  }

  has(name: string): boolean {
    return this.#read(name) !== undefined;
  }

  text(name: string): string {
    const value = this.#read(name);
    if (typeof value !== "string") {
      throw new UnknownAnswerError();
    }
    return value;
  }

  textOrNull(name: string): string | null {
    return this.#read(name) === null ? null : this.text(name);
  }

  number(name: string): number {
    const value = this.#read(name);
    if (typeof value !== "number") {
      throw new UnknownAnswerError();
    }
    return value;
  }

  numberOrNull(name: string): number | null {
    return this.#read(name) === null ? null : this.number(name);
  }

  flag(name: string): boolean {
    const value = this.#read(name);
    if (typeof value !== "boolean") {
      throw new UnknownAnswerError();
    }
    return value;
  }

  /** One of the values that the API can send. */
  choice<T extends string>(name: string, values: readonly T[]): T {
    const value = this.#read(name);
    const found = values.find((candidate) => candidate === value);
    if (found === undefined) {
      throw new UnknownAnswerError();
    }
    return found;
  }

  list(name: string): readonly unknown[] {
    const value: unknown = this.#read(name);
    if (!Array.isArray(value)) {
      throw new UnknownAnswerError();
    }
    return value;
  }

  object(name: string): Fields {
    return new Fields(this.#read(name));
  }

  objectOrNull(name: string): Fields | null {
    return this.#read(name) === null ? null : this.object(name);
  }
}
