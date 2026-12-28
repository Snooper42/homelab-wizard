import type { ComponentChildren } from 'preact';
import { Box, BoxRow } from '../settings/Box';

/** The folders a move or a restore waits for, which this computer doesn't have, each chosen right here. */
export function MissingFolders({ folders, choose, children }: { folders: move.Folder[]; choose: (key: string) => void; children?: ComponentChildren }) {
  if (!folders.length) return <>{children}</>;
  return (
    <Box id="missingFolders" head="Not on this computer" foot={children}>
      {folders.map((f) => {
        const what = f.what.replace(/^the /, '').replace(/^./, (c) => c.toUpperCase());
        return <BoxRow key={f.key} name={<strong>{what}</strong>} sub={<span title={f.path}>{f.path}</span>}
          end={<button type="button" class="small" aria-label={`Choose a folder: ${what}`} onClick={() => choose(f.key)}>Choose…</button>} />;
      })}
    </Box>
  );
}
