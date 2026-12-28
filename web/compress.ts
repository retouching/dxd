import { promisify } from "node:util";
import { brotliCompress, constants } from "node:zlib";
import type { Plugin } from "vite";

const brotli = promisify(brotliCompress);
const TEXT = /\.(?:js|css|svg)$/;

/** Writes a copy of each text compressed with Brotli, which dxd sends to the browsers that read it. dxd completes the pages when it starts, so they have none. */
export function compress(): Plugin {
  return {
    name: "dxd-compress",
    apply: "build",
    generateBundle: {
      order: "post", // the other plugins still change the scripts before
      async handler(_, bundle): Promise<void> {
        await Promise.all(
          Object.values(bundle)
            .filter(({ fileName }) => TEXT.test(fileName))
            .map(async (file) => {
              const text = Buffer.from(file.type === "chunk" ? file.code : file.source);
              const source = await brotli(text, {
                params: { [constants.BROTLI_PARAM_SIZE_HINT]: text.length },
              });
              if (source.length < text.length) {
                this.emitFile({ type: "asset", fileName: `${file.fileName}.br`, source });
              }
            }),
        );
      },
    },
  };
}
