import { Link } from "@tanstack/react-router";
import { type ReactElement, useCallback, useState } from "react";
import type { SiteControls, SitePage } from "@/admin/site";
import { Check } from "@/components/form/Check";
import { TextArea } from "@/components/form/TextArea";
import { BackLink } from "@/components/panel/BackLink";
import { Loaded } from "@/components/panel/ListView";
import { panelButton } from "@/components/panel/look";
import { PageForm } from "@/components/panel/PageForm";
import { PageHead } from "@/components/panel/PageHead";
import { usePanel } from "@/components/panel/panelContext";
import { useLoad } from "@/library/useLoad";
import { checkText } from "@/pages/text";
import { PAGE_TITLES } from "@/pages/types";

interface PageEditorProps {
  site: SiteControls;
  /** The name of the page in its address, which can be wrong. */
  name: string;
}

/** The text of one page of the site. */
export function PageEditor({ site, name }: PageEditorProps): ReactElement {
  const load = useLoad(
    useCallback(
      async (signal: AbortSignal) => {
        const page = (await site.pages(signal)).find((one) => one.name === name);
        if (!page) {
          throw new Error("This site has no page with this name.");
        }
        return page;
      },
      [site, name],
    ),
  );
  return (
    <>
      {load.state.status !== "ready" && (
        <div className="mb-2.5">
          <BackLink to="/admin/pages" page="Pages" />
        </div>
      )}
      <Loaded load={load}>{(page) => <Editor site={site} page={page} />}</Loaded>
    </>
  );
}

function Editor({ site, page }: { site: SiteControls; page: SitePage }): ReactElement {
  const { refresh, say } = usePanel();
  const [saved, setSaved] = useState(page);
  const [typed, setTyped] = useState({ content: page.content, enabled: page.enabled });
  const title = PAGE_TITLES[page.name];
  return (
    <>
      <PageHead title={title} back={<BackLink to="/admin/pages" page="Pages" />}>
        {saved.enabled && (
          <Link to={`/${page.name}`} target="_blank" className={panelButton("other")}>
            Open the page
          </Link>
        )}
      </PageHead>
      <PageForm
        values={typed}
        check={checkText}
        changed={typed.content !== saved.content || typed.enabled !== saved.enabled}
        save={async (values) => {
          setSaved(await site.savePage(page.name, values));
          refresh(); // the links of the site change with the pages that are online
          say(values.enabled ? `${title} is online.` : `${title} is saved, and hidden.`);
        }}
      >
        {(refusals) => (
          <div className="grid gap-2">
            <Check
              label="Online, so anyone can read it"
              checked={typed.enabled}
              onChange={(enabled) => setTyped({ ...typed, enabled })}
            />
            <TextArea
              label="Text"
              name="content"
              rows={14}
              prose
              hint={
                <>
                  An empty line starts a paragraph. A line that starts with <b>#</b> is a title, and
                  a line that starts with <b>-</b> is an item of a list. Addresses become links.
                </>
              }
              value={typed.content}
              onChange={(content) => setTyped({ ...typed, content })}
              refusal={refusals.content}
            />
          </div>
        )}
      </PageForm>
    </>
  );
}
