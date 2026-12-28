import type { VNode } from "preact";
import { useState } from "preact/hooks";
import { Field } from "@/components/form/Field";
import { FormDialog } from "@/components/panel/FormDialog";
import { checkAlbumName } from "@/library/names";
import type { Album, NewAlbum } from "@/library/types";
import { PASSWORD_LENGTH } from "@/upload/options";

interface AlbumFormProps {
  create: (album: NewAlbum) => Promise<Album>;
  /** What to do with the new album. An error stays in the form. */
  onCreated: (album: Album) => Promise<void> | void;
  onClose: () => void;
}

/** Asks for the name of a new album, and for a password when it is private. */
export function AlbumForm({ create, onCreated, onClose }: AlbumFormProps): VNode {
  const [name, setName] = useState("");
  const [isPrivate, setPrivate] = useState(false);
  const [password, setPassword] = useState("");
  const [created, setCreated] = useState<Album>(); // the next step can fail and start again
  return (
    <FormDialog
      title="Create an album"
      values={{ name, password: isPrivate ? password : null }}
      check={(album) => {
        const mistake = checkAlbumName(album.name);
        return {
          ...(mistake && { name: mistake }),
          ...(album.password !== null &&
            [...album.password].length < PASSWORD_LENGTH && {
              password: `Use at least ${PASSWORD_LENGTH} characters.`,
            }),
        };
      }}
      send={async (values) => {
        const album = created ?? (await create(values));
        setCreated(album);
        await onCreated(album);
      }}
      texts={{ button: "Create", running: "Creating…", failure: "The album was not created." }}
      onClose={onClose}
    >
      {(refusals) => (
        <>
          <Field label="Name" name="name" value={name} onChange={setName} refusal={refusals.name} />
          <label className="flex items-center gap-2 py-1 pointer-coarse:min-h-10">
            <input
              type="checkbox"
              checked={isPrivate}
              onChange={({ currentTarget }) => setPrivate(currentTarget.checked)}
              className="box"
            />
            Ask for a password to open it
          </label>
          {isPrivate && (
            <Field
              label="Password"
              name="password"
              type="password"
              autoComplete="new-password"
              hint={`At least ${PASSWORD_LENGTH} characters`}
              value={password}
              onChange={setPassword}
              refusal={refusals.password}
            />
          )}
        </>
      )}
    </FormDialog>
  );
}
