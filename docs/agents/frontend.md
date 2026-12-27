# Frontend rules

The site is a single page app in `web/`. Its stack is React, TypeScript, Vite, Tailwind CSS and TanStack Router, with Biome and Vitest.

## Structure

| Path | Content |
|---|---|
| `web/src/routes` | One file per page. `routeTree.gen.ts` is generated |
| `web/src/components` | What the pages show |
| `web/src/upload` | Upload queue, dropped and pasted files, sizes and dates |
| `web/src/fake` | Example settings and uploads, and a `Send` that answers in place of the server |
| `web/src/mascots.ts` | The mascots |
| `web/src/styles.css` | Fonts, colors and the utilities of the pixel look |
| `web/art` | Python scripts that write the fonts and the pictures |
| `web/licenses` | Licenses of the fonts and of Tailwind CSS |
| `web/tests` | Tests |

- `Home` receives its settings, its mascot and its `Send` function as props. A lint rule keeps `web/src/fake` out of it.
- The fields of the API keep the names of [api.md](../api.md).

## Code

TypeScript and Biome run with strict rules, in `tsconfig.base.json` and `biome.json`. Fix the code instead of turning a rule off.

- No `any`, no type assertion and no `!`. Narrow `unknown` values with a check. `as const` is allowed.
- Every declared function has a return type. Inline callbacks take theirs from the context.
- Describe states that exclude each other with a union, such as `UploadState`, never with several booleans.
- Props have a named interface. Arrays in props and in the types of the API are `readonly`.
- Every promise is awaited, returned or kept.
- Components are functions with a named export, one main component per file. Constants and helpers have their own file.
- An effect cleans up what it starts. Derive a value during the render instead of copying it into a state.
- Export only what another file uses.
- `tsconfig.app.json` covers `src` without the types of Node.js. `tsconfig.node.json` covers the tests and the config of Vite.

## Look

- The pixel fonts are sharp at one size each. Use `pixel-14` and `pixel-16`, never another size. The title uses `site-title`.
- Lines are 2 pixels wide and corners are square. There are no blurred shadows and no gradients: shades are dithered.
- Name colors by role, such as `accent` or `tile`. `alert` and `link` are the same for every mascot.
- Text needs a contrast of 4.5:1 with every mascot. `on-accent` is the color of the text on `accent`.
- High contrast removes the backgrounds. Use `marked` when a background says that something is selected or done.
- With reduced motion, nothing turns or slides.
- Every element works with a keyboard and has a visible focus. Touch targets are at least 40 pixels high.

## Mascots

Each visit shows one mascot at random, with its colors. To add one:

1. Remove the background of the drawing and save it as `<key>.png`, in a folder outside the repository.
2. Add its frame, ring, sky and palette to `MASCOTS` in `web/art/pictures.py`, and run the script on that folder.
3. Add it to `web/src/mascots.ts`.
4. Add its colors to `web/src/styles.css`, under `[data-mascot="<key>"]`, in the same order.

## Security

- No script, style, font or picture comes from another site.
- Assets stay in files, never in `data:` addresses, so the content policy can stay at `'self'`.
- Only show a preview of the image types listed in `useUploads.ts`. The browser runs scripts in others, such as SVG.
- Never write a password, a token or a link of a person to the storage of the browser.

## Licenses

Everything the site ships must be compatible with the AGPL v3. Keep its license in `web/licenses`, never in `web/public`.

| Part | Comes from | License |
|---|---|---|
| Pixel fonts, letters of the ring | DejaVu Sans, DejaVu Sans Mono | `dejavu.txt`, also in the metadata of each font |
| Title font, favicon | Jacquard 24 | `jacquard.txt`, also in the metadata of the font |
| Base styles | Tailwind CSS | `tailwindcss.txt` |
| JavaScript packages | npm | `licenses/javascript.md` in the built site, written by the build |

## Sources

- [React](https://react.dev/reference/react), [TanStack Router](https://tanstack.com/router/latest/docs/framework/react/overview), [Vite](https://vite.dev/config/), [Tailwind CSS](https://tailwindcss.com/docs), [Biome](https://biomejs.dev/linter/), [Vitest](https://vitest.dev/config/), [Testing Library](https://testing-library.com/docs/queries/about/)
