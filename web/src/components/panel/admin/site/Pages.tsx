import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import type { SiteControls, SitePage } from "@/admin/site";
import { Loaded } from "@/components/panel/ListView";
import { ROW_BUTTON } from "@/components/panel/look";
import { PageBody } from "@/components/panel/PageBody";
import { PageHead } from "@/components/panel/PageHead";
import { SettingRows } from "@/components/panel/SettingRows";
import { useLoad } from "@/library/useLoad";
import { PAGE_TITLES } from "@/pages/types";
import { formatDate } from "@/upload/format";

function describe({ enabled, content, updated_at: changed }: SitePage): string {
  if (content === "") {
    return enabled ? "Online, without text" : "Hidden, without text";
  }
  return `${enabled ? "Online" : "Hidden"}, changed on ${formatDate(changed)}`;
}

/** The texts of the site that admins write. */
export function Pages({ site }: { site: SiteControls }): ReactElement {
  return (
    <>
      <PageHead title="Pages" />
      <p className="mb-3 text-pretty">
        The pages that are online have a link at the bottom of the home page.
      </p>
      <Loaded load={useLoad(site.pages)}>
        {(pages) => (
          <PageBody>
            <SettingRows
              label="Pages"
              rows={pages.map((page) => ({
                title: PAGE_TITLES[page.name],
                text: describe(page),
                action: (
                  <Link
                    to="/admin/pages/$name"
                    params={{ name: page.name }}
                    aria-label={`Edit: ${PAGE_TITLES[page.name]}`}
                    className={ROW_BUTTON}
                  >
                    Edit
                  </Link>
                ),
              }))}
            />
          </PageBody>
        )}
      </Loaded>
    </>
  );
}
