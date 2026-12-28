import type { ReactElement } from "react";
import { Files } from "@/components/panel/files/Files";
import { FILE_ACTIONS, readWindow } from "@/components/panel/window/actions";
import { useListQuery } from "@/library/useListQuery";
import type { PageProps } from "@/router/routes";

export function Page({ api, rest }: PageProps): ReactElement {
  return (
    <Files
      library={api.library}
      opened={readWindow(FILE_ACTIONS, rest)}
      {...useListQuery("/files")}
    />
  );
}
