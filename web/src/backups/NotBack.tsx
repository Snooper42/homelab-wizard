import { Box, BoxRow } from '../settings/Box';

/** What a move's file or a restore leaves on its own drive (photos, Jellyfin's library), with none of it here yet. */
export const NotBack = ({ names }: { names: string[] }) => (
  <Box head="Not here yet">
    {names.map((name) => <BoxRow key={name} name={<strong>{name}</strong>} sub="On its own drive: plug it in, or restore it in Duplicati" />)}
  </Box>
);
