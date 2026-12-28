import { type ReactElement, useCallback, useEffect } from "react";
import { useNotice } from "@/components/account/useNotice";
import { buttonLook } from "@/components/buttonLook";
import { FigurePage } from "@/components/FigurePage";
import { SIZE } from "@/components/form/size";
import { PageMessage } from "@/components/PageMessage";
import { FileLinks } from "@/components/private/FileLinks";
import { FilePassword } from "@/components/private/FilePassword";
import { SiteLink } from "@/components/SiteLink";
import { FileMissingError, type SharedFiles } from "@/library/types";
import { useLoad } from "@/library/useLoad";
import type { Mascot } from "@/mascots";
import { formatSize } from "@/upload/format";

interface PrivateFileProps {
  mascot: Mascot;
  files: SharedFiles;
  id: string;
}

/** The page of the link of a private file. The link keeps working when the file becomes public. */
export function PrivateFile({ mascot, files, id }: PrivateFileProps): ReactElement {
  const { state, reload } = useLoad(
    useCallback(
      (signal) => (id ? files.open(id, signal) : Promise.reject(new FileMissingError())),
      [files, id],
    ),
  );
  const { notice: unlocked, heading, show } = useNotice<string>(() => undefined);
  const name = state.status === "ready" ? state.value.name : undefined;

  useEffect(() => {
    if (name !== undefined) {
      document.title = name;
    }
  }, [name]);

  if (state.status === "ready") {
    const file = state.value;
    const url = file.visibility === "public" ? file.url : unlocked;
    return (
      <FigurePage mascot={mascot} title={file.name} heading={heading}>
        <p className="mt-2 wrap-anywhere">
          {formatSize(file.size)}, {file.type.split(";")[0]}
        </p>
        {url === undefined ? (
          <FilePassword unlock={async (password) => show(await files.unlock(id, password))} />
        ) : (
          <FileLinks
            url={url}
            note={
              file.visibility === "public"
                ? "This file is public."
                : "These links expire 5 minutes after their last use."
            }
          />
        )}
      </FigurePage>
    );
  }
  if (state.status === "failed" && state.error instanceof FileMissingError) {
    return (
      <FigurePage mascot={mascot} title="This file does not exist">
        <p className="mt-2">Its link is incomplete, or the file expired or was deleted.</p>
        <div className="mt-4 grid">
          <SiteLink className={`${buttonLook("main")} ${SIZE}`}>
            <span className="w-even">Go to the home page</span>
          </SiteLink>
        </div>
      </FigurePage>
    );
  }
  return (
    <FigurePage mascot={mascot} title="Private file">
      <PageMessage reason={state.status === "failed" ? state.reason : undefined} onRetry={reload} />
    </FigurePage>
  );
}
