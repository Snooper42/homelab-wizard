// A disk's state, the same everywhere it shows (the Settings handoff, PR 2): Setup's tile, Settings › Storage, Home and
// Analytics give one disk one colour and one word. low is the disk at its last few GB (the backend's red); filling is
// at or under DISK_WARN_PERCENT free (yellow); neither, nothing to say.

export type DiskTone = '' | 'warn' | 'bad';
type DiskLike = { low?: boolean; filling?: boolean } | null | undefined;

/** The disk's colour: bad when nearly full, warn when getting full, '' when fine. */
export const diskTone = (d: DiskLike): DiskTone => (d?.low ? 'bad' : d?.filling ? 'warn' : '');

/** The disk's state in two words, or '' when there is nothing to say. */
export const diskWord = (d: DiskLike): string => (d?.low ? 'Nearly full' : d?.filling ? 'Getting full' : '');
