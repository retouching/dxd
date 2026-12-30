# Frontend rules

The site is a single page app in `web/`. Its stack is Preact, TypeScript, Vite and Tailwind CSS, with Biome and Vitest. Its router is its own. dxd [serves it](../architecture.md#site).

## Structure

| Path | Content |
|---|---|
| `web/src/router` | The router: the addresses, the page of each one, the history and the links |
| `web/src/routes` | One file per page. `panel` holds the ones of the panel, and its frame |
| `web/src/components` | What the pages show |
| `web/src/components/account` | The pages to log in, to create an account and to choose a new password |
| `web/src/components/panel` | The pages for people who are logged in: their files, their albums and their account. `admin` holds the ones for admins |
| `web/src/components/album` | The page of the link of an album |
| `web/src/components/private` | The page of the link of a private file |
| `web/src/components/pages`, `web/src/pages` | The FAQ, Privacy and Terms pages with the format of their text, and the page that explains the upload API with its list of errors |
| `web/src/components/form` | The fields, and the form that checks them |
| `web/src/components/lost` | The scenes of the page that does not exist, and what the mascots say there |
| `web/src/api` | Calls to the API: requests, sessions, uploads in parts, errors |
| `web/src/account` | What keeps somebody logged in: the saved session, the proofs that sign its requests, the passkeys of the browser. Also the settings of the account, its QR code and its ShareX config |
| `web/src/admin` | What admins can do: types, checks and texts |
| `web/src/library` | Types of the files and the albums, rules of their names, and the hooks of lists: page, search, selection |
| `web/src/captcha` | Loads the widget of the captcha provider, and says when an action needs it |
| `web/src/upload` | Upload queue, dropped and pasted files, sizes and dates, types of the API |
| `web/src/mascots.ts` | The mascots |
| `web/src/styles.css` | Fonts, colors and the utilities of the pixel look |
| `scripts` | Python scripts that write the fonts and the pictures, the ones of `README.md` and `CHANGELOG.md` too |
| `web/mock` | An API in memory, for the tests and for `pnpm mock` |
| `web/tests` | Tests |
| `web/vite` | The steps of the build: `chunks.ts` puts the modules in the files of the scripts, `preload.ts` makes the first page load the scripts of the home page, `compress.ts` compresses the scripts and the styles with Brotli |
| `web/embed.go` | Puts the built site in the program |

- `Home` receives its settings, its account, its mascot, its captcha and its `Send` function as props. Only the files of `routes` know the `Api`, which the router gives them.
- A page that needs the settings of the site or the account is inside `WithSite`, which shows the loading and the errors. It starts with `api.known()`, what the last page learned, and asks the server again. The panel waits for the answer, with `fresh`: it never opens with an old account. It also gives the page `logOut`, for its `SiteLinks`: the page stays, with no account. `PageMessage` is what a page shows while it loads its content or cannot read it.
- `router/addresses.ts` lists the path of each page with the windows above it, and `router/routes.ts` the file of each page. To add a page, add it to both, and write a component called `Page` in its file.
- No page has the path `/api`, which is the default address of the API.
- `/upload-api` explains to everyone the uploads with an API key, from [api.md](../api.md#uploads). Change both together. A test compares the errors of `pages/uploadErrors.ts` with that file. `pages/uploadExamples.ts` holds the same upload in each language, and `pages/partExamples.ts` the commands and the programs of an upload in parts. The end-to-end tests run the first example for curl and both programs in JavaScript. After a change, run the other commands and the programs in Python by hand, with the package `requests`.
- `Link` takes a whole address, such as `/albums/p7w3n8rt5c`. TypeScript refuses the ones that no page has. The code of a page loads when somebody points at one of its links.
- The router asks for what a page needs before it shows it: the text of the FAQ, or the account for the panel. The page before stays on the screen until the answer comes, for 300 milliseconds at most. After that, the `Waits` component of the page says that it loads. Only the first page of a visit loads its content by itself.
- When the code of a page is gone, because dxd has a new version, the router loads the whole site again.
- The site uses Preact without `preact/compat`, which would add 4 kB. Import from `preact` and `preact/hooks`. Some habits from React do not work, and TypeScript does not refuse the first three:
  - A text field calls `onInput` at each letter. `onChange` waits until the field loses the focus.
  - A number in `style` has no unit. Write `"12px"`.
  - The attributes of an SVG keep their real names, such as `shape-rendering`.
  - `translate` takes `false`, not `"no"`. `spellcheck` is in lower case, and `className` never takes `false`.
  - An event has the field in `currentTarget`.
- `flushSync` updates the page before the next line, to move the focus to something new. `useLatest` gives an effect a function that always runs its last version.
- In development, a change of a component loads the page again.
- What a page must have as soon as it shows, such as its title, the address of a link or a listener of the keyboard, comes from `useLayoutEffect`. `useEffect` can run after the page is on the screen, and after the next click: an effect that moves the focus is always a `useLayoutEffect`.
- Preact updates the page between two listeners of the same click. When a parent also listens to the click of a link, the link already opened its page or its window. What must come before, such as giving the focus back to a button, goes in `onClickCapture`.
- An answer can come after a logout, a login or a change of page. Check that it is still about the current session or page before it changes something.
- `Loading` is the only message about an answer that is late. It is hidden for 300 milliseconds, so most answers come without it.
- A lint rule keeps `web/mock` out of `web/src`, so the built site never holds it.
- `dxd` writes the address of the API and the path of the site in `index.html`. Read them with `readAddress`, never from the address of the page. In the place of a `Link`, build the address with `useSitePath`.
- The address of the private files has its own page, `private.html`, which starts with `src/private.tsx` and has no router. `dxd` writes the addresses of the API and of the site in it. A component that both pages use links to the home page with `SiteLink`, never with a `Link`. `SiteLink` takes its link from `HomeLink`: the root of the site gives the one of the router, and `private.tsx` gives a plain one. A test builds the site and fails when the page of the private files loads the router.
- Each page has its own script. `chunks.ts` puts the modules that several pages share in a few files, by the pages that use them, so a page never loads one file per component. A test counts the scripts of the main pages.
- Check a form before the request with the rules of the server, and give the focus to the first field to correct. `CheckedForm` does both, and shows the captcha when the server asks for one. When a page replaces its form with a message, give the focus to the title.
- `Page` holds the mascot, the title and the panel. A page gives it the content of the panel. In `FigurePage`, which the pages of `components/account`, the albums and the FAQ use, the mascot leans on the panel, beside the name of the site.
- Every page leads home with the name of the site and with a "Home" button or link. `FigurePage` has the button next to its title, the panel has it in `SiteBar`, and `SiteLinks` has a link for the pages without a figure.
- Nothing moves from one page to the next, or while a page loads. Center what depends on the width of the window with `100vw`, never with `mx-auto` or `%`: a scroll bar would move it. Give the message that loads the width of the page that comes, and the height of the form that comes. The panel of a text or of an album reaches the bottom of the window, with its `foot` on its last line and the links of the site below, so they keep their place whatever the length of the text. Check with a slow server, such as `/?delay=400` in `pnpm mock`.
- Buttons, and links that look like one, take their look from `buttonLook`. Tabs take theirs from `tabLook`.
- `Send` rejects with a `CaptchaRequiredError` when the server asks for a captcha. The files then wait until somebody solves it.
- The fields of the API keep the names of [api.md](../api.md).

## Panel

`routes/panel/frame.tsx` holds the frame of the panel: it chooses the mascot, asks for the account and leads people without one to the login page. `useToLogin` keeps the address of the page in the state of the history, never in the address, and the login page comes back to it. Its pages are in `routes/panel`.

- `usePanel` gives a page the account, `refresh` to ask again for the account, the settings of the site and the numbers of the menu after a change, and `say` to tell what an action did.
- A list keeps its page and its search in the address, with `useListQuery`. `useLoad` asks for it, and `ListView` shows it with its loading, its errors and its pages.
- `SettingRows` shows things that have a name, a state and one action, all with the same width (`ROW_BUTTON`).
- `PageForm` is a form that takes the whole page, such as the settings. Its button stays visible, and a dialog asks before the person leaves changes that are not saved. What it says about a wrong field goes away once the field is right.
- `BadgesField` edits a list of short texts, such as the blocked types: people type to add one, and press one to remove it. The form reads the text that is not a badge yet, so saving never loses it.
- `PageHead` is the top of every page, in a light tint of the mascot, above a line that crosses the page. It holds the title, the buttons, the search, the `note` that says what the page is about, and the `tabs` of a page in several parts. Never put a description below it. `PageBody` starts with a space, so its first row has no line above it.
- What ends a page goes in its `PageFoot`, never in a last line of the content.
- A page inside another one has a `BackLink` at the left of its title.
- `Overview` shows amounts to compare with `Shares`, and the uploads of each day with `DailyUploads`. A mark uses `accent-dark`, which stands out from the panel with every mascot. The numbers of a chart are also in a table.
- `Rows` shows the columns of a list. Below 720 pixels, one line of text replaces them.
- A page has one button with the color of the mascot at most: its main action, at the top right, or in the footer of a `PageForm`. Every button comes from `panelButton` or `SQUARE`, so they all have the same height.
- `PanelMenu` shows one list at a time: the pages of the account, or the ones for admins. An admin turns between them with "User" and "Admin", and the address says which one is open. The username, "Log out" and the storage stay at the bottom of both.
- On a large window (`tall:`), the frame of the panel has the height of the screen. The head of the page and its `PageFoot`, which holds the `Pager`, stay in place, and `PageBody` scrolls between them. Put the rows of a new page in a `PageBody`. A small window scrolls the whole page. Inside a `Dialog`, show the list and its `Pager` without them. Every area that scrolls uses the `scroller` class, for a bar in the colors of the mascot.
- A row shows its main link and at most two square buttons. The other actions are in its `RowMenu`.
- Each window above a page has its own address: the one of its page, its action, then its item, such as `/files/rename/k2m9x4qd7a` or `/albums/new`. Add an action to the list of its page in `window/actions.ts`. The page reads it with `readWindow`, and shows the window. An action that is not in the list leads to the page that does not exist.
- Open a window with a link: a `MenuLink` in a `RowMenu`, or a `Link`, both with `ABOVE`. `useWindow` closes it, and goes to its page with `CLOSED` when a link from elsewhere opened it. The Back button closes it too, and `Subject` finds the item of a link that the page does not show.
- Use no address for a window that shows a secret once or that asks who is there.
- `useListPage` holds what every page with a list does: it reads the list, closes the window above it, and reads the list again after a change. `useListQuery` keeps the page and the search in the address.
- `AccountPage` shows one account to admins, in three tabs with their own addresses: its actions, its files and its albums. `SiteList` shows the files and the albums, the ones of everyone too. From there, `ChooseAccount` is the window that leads to the ones of one account.
- `AdminOnly` keeps the pages of `/admin` away from the other accounts. The API refuses them too.
- `FormDialog` asks for a value and `ConfirmDialog` asks before something that cannot be restored. An error stays in the dialog, with what people typed. The first field has the focus, or the button that `first` names in a dialog without a field. In another `Dialog`, `data-first` marks what has the focus. A browser gives no focus to a link without an address, so show the dialog once the link has one.
- `ApiKeyWindow` and `ShareXWindow` share one API key per account. `POST /v1/me/api-key` replaces a key that exists, so call `ensureKey`, which reads the key first, and `replaceKey` only after the question of `ReplaceKey`.
- Run an action that needs sudo mode with `confirmed` of `usePanel`. When the API answers `sudo_required`, a dialog asks for the password or the code, then the action runs again. Do not list these actions in the site: the API decides.
- `useTwoFactorLock` shows `TwoFactorNeeded` in the place of every page to an admin without two-factor login, because the API refuses the other routes. It stays until the window with the recovery codes closes.
- Give the focus to something that appears in a `useLayoutEffect`. A `useEffect` can run after the display, and what people type in between is lost.
- After a change, call `finish` of `useWindow`. It gives the focus to the title of the page, because the row that had it can be gone.

## API

- Read each answer with `Fields`, which checks the type of every field that the site uses.
- Choose the text of an error from its code, in `errors.ts`. Show the `detail` of the API for the other codes only.
- Send a part, or the end of an upload, again when the server does not answer, or answers `rate_limited`, `service_unavailable` or `internal_error`. `retry.ts` holds the pauses.
- While the antivirus reads a file, the end of its upload answers with `scanning`. Send it again at once: the server waits before each answer.
- Keep the token of the anonymous session in memory, and open another one when the API refuses it.
- Keep the access token of an account in memory too, and renew it when the API refuses it. Only `browserStore` writes what renews it, as [security.md](security.md#refresh-tokens) asks.
- The first step of a login goes through the anonymous session, which needs the captcha. Both steps use the same key for their proofs.
- `accountCalls` sends the requests of an account. It turns `sudo_required` into a `SudoRequiredError`.
- When the API changes, change `web/mock` too. The end-to-end test of the site runs against the real one.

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

- The pixel fonts are sharp at one size each. Use `pixel-14` and `pixel-16`, never another size. The name of the site uses `site-title`, at 43 pixels or more by steps of 21.5, and `site-name` in the panel.
- Each pixel font has two files. The letters of Western Europe are in the first one. Browsers load the second one, `-extended`, when a name needs one of its letters. When `scripts/fonts.py` moves a letter from one to the other, change the `unicode-range` of `styles.css` too.
- Lines are 2 pixels wide and corners are square. There are no blurred shadows and no gradients: shades are dithered.
- `SizeField` asks for a size: an amount and its unit. `writeSize` chooses the unit that is the easiest to read, and `readSize` keeps every byte of a size that did not change.
- Everything that people fill in uses `field`, so all of it has the same height, frame and background. The frame gets thicker with the focus and red with an error.
- The theme removes the colors of Tailwind. A class such as `bg-white` only works for a color of `styles.css`.
- Draw arrows, crosses and other signs with `Icon`, never with a character of the font.
- Name colors by role, such as `accent` or `tile`. `alert`, `warning` and `link` are the same for every mascot. `warning` is for shapes such as a bar, never for a text.
- Text needs a contrast of 4.5:1 with every mascot. `on-accent` is the color of the text on `accent`.
- High contrast removes the backgrounds. Use `marked` when a background says that something is selected or done.
- With reduced motion, nothing turns or slides.
- Every element works with a keyboard and has a visible focus. Touch targets are at least 40 pixels high.

## Mascots

Each visit shows one mascot at random, with its colors, and keeps it from page to page until the site is loaded again. To add one:

1. Remove the background of the drawing and save it as `<key>.png`, in a folder outside the repository.
2. Add its frame, ring, sky and palette to `MASCOTS` in `scripts/pictures.py`, and run the script on that folder.
3. Add it to `web/src/mascots.ts`. `sink` is what the panel hides of its figure. `middle` places it on the menu of the panel, and everything above this edge has to fit in the width of the menu. `left` and `beside` place it in `FigurePage`: the first column that touches the panel, and where the name of the site starts beside it. The number of columns between the two is even, so the name starts on a whole pixel.
4. Write what it says in `web/src/components/lost/lines.ts`.
5. Add its colors to `web/src/styles.css`, under `[data-mascot="<key>"]`, in the same order.
6. Run `scripts/readme.py`, which adds it to the title of `CHANGELOG.md`.

The script writes the medallion, the whole figure and its sky as WebP without loss, which keeps every pixel. Only the bottom of a figure can be cut: a panel hides it. If the drawing is cut on a side, finish this side by hand, or take another drawing for the figure, save it as `<key>-figure.png` and add it to `FIGURES`.

## The page that does not exist

An address without a page shows one of three scenes at random, with the mascot of the visit: a visual novel, a puzzle with a missing piece, or a window that leaves a trail. Closing the window shows the next scene with the next mascot, who stays for the next pages.

- A figure never gets out of its window.
- The title of the window says that there is no page, and the link to the home page is always visible. The rest is a game.
- The mascots speak in character. Their lines are original, not quotes, and they are the only texts of the site without a neutral tone. A line has at most 90 characters.
- The code of this page is in its own file, which the home page does not load.

## README and changelog

Their pictures are in `.github/assets`. `scripts/readme.py` draws all of them except `screens.webp`, which `scripts/screens.py` makes from three screens of the site. `scripts/screens.html` draws the devices around them: a 13.3-inch laptop, a Pixel Tablet and a Pixel 10, with the proportions and the screen sizes of the real ones.

- Titles and banners have a version for the light themes of GitHub, `-day`, and one for its dark themes, `-night`. Show them with `<picture>`.
- A portrait keeps the frame and the size of the drawing in the medallion of the site. Never zoom in on it.
- A title is a picture in a heading, with its text in `alt`. Put `<a name="...">` before it, so other pages can link to it.
- To add a title, add its word to `TITLES` in the script. Its width in the page is half the width of the file.
- Take the three screens of `screens.webp` in `pnpm mock`, at two pixels per CSS pixel and with reduced motion, as a touch device for the tablet and the phone. The window is the screen of the device without the bars that `screens.html` adds. Take them again when one of these pages changes:

  | Screen | Device | Address | Window |
  |---|---|---|---|
  | Files | Laptop | `/files`, after a login as `issei` on `/login?mascot=akeno` | 1536 × 780 |
  | Album | Tablet | `/album/p7w3n8rt5c?mascot=asia` | 1280 × 764 |
  | Upload | Phone | `/?example=uploads&mascot=rias`, once a file is at 42% | 360 × 764, scrolled to the top |

## Security

- No script, style, font or picture comes from another site. The widget of the captcha is the only exception, and it loads only when somebody has to solve one.
- Assets stay in files, never in `data:` addresses, because the content policy refuses them. It also refuses inline scripts and styles in the HTML.
- A new kind of request needs a change of `websitePolicy`, in `internal/httpapi/website.go`.
- Never write a password, a token or a link of a person to the storage of the browser.

## Licenses

Everything the site ships must be compatible with the AGPL v3. List it with a link to its license in the License section of [README.md](../../README.md).

- `scripts/fonts.py` writes the copyright of each font and the address of its license in its metadata.
- The site holds no text of a license. It links to the repository, whose README has the links.

## Sources

- [Preact](https://preactjs.com/), [Vite](https://vite.dev/config/), [Tailwind CSS](https://tailwindcss.com/docs), [Biome](https://biomejs.dev/linter/), [Vitest](https://vitest.dev/config/), [Testing Library](https://testing-library.com/docs/queries/about/)
