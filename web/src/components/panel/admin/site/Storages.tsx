import type { ReactElement } from "react";
import type { SiteControls, SiteStorage } from "@/admin/site";
import { Loaded } from "@/components/panel/ListView";
import { ROW_BUTTON } from "@/components/panel/look";
import { PageBody } from "@/components/panel/PageBody";
import { PageHead } from "@/components/panel/PageHead";
import { usePanel } from "@/components/panel/panelContext";
import { SettingRows } from "@/components/panel/SettingRows";
import { useAction } from "@/components/useAction";
import { useLoad } from "@/library/useLoad";
import { formatSize } from "@/upload/format";

function describe({ enabled, used, disk_free: free, disk_total: total }: SiteStorage): string {
  const space =
    free === null || total === null
      ? "Its disk does not answer."
      : `${formatSize(free)} free of ${formatSize(total)}.`;
  return `${enabled ? "On" : "Off"}, with ${formatSize(used)} of files. ${space}`;
}

/** The disks of the server. An admin chooses the ones that take new files. */
export function Storages({ site }: { site: SiteControls }): ReactElement {
  const { say } = usePanel();
  const { running, problem, run } = useAction();
  const load = useLoad(site.storages);

  function turn({ name, enabled }: SiteStorage): Promise<void> {
    return run(async () => {
      await site.turnStorage(name, !enabled);
      load.reload();
      say(enabled ? `${name} takes no new file.` : `${name} takes new files.`);
    });
  }

  return (
    <>
      <PageHead title="Storages" />
      <p className="mb-3 text-pretty">
        New files go to the first storage that is on and has room. The files of a storage that is
        off stay online.
      </p>
      <Loaded load={load}>
        {(storages) => (
          <PageBody>
            <p role="alert" className="text-alert mb-3 font-bold empty:hidden">
              {problem ??
                (storages.some(({ enabled }) => enabled)
                  ? undefined
                  : "Every storage is off, so nobody can upload.")}
            </p>
            <SettingRows
              label="Storages"
              rows={storages.map((storage) => ({
                title: storage.name,
                text: describe(storage),
                action: (
                  <button
                    type="button"
                    aria-disabled={running}
                    aria-label={`Turn ${storage.enabled ? "off" : "on"}: ${storage.name}`}
                    onClick={() => turn(storage)}
                    className={ROW_BUTTON}
                  >
                    {storage.enabled ? "Turn off" : "Turn on"}
                  </button>
                ),
              }))}
            />
          </PageBody>
        )}
      </Loaded>
    </>
  );
}
