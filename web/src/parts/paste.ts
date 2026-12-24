// Putting a key in with one press: what the clipboard holds, and the page a new one is made on.
import { go, onPhone } from '../core';

/** What the clipboard holds: '' when it may not be read here, and a field to paste in shows instead. */
export async function pasted(): Promise<string> {
  const rt = window.runtime as { ClipboardGetText?: () => Promise<string> } | undefined;
  try { return (await (rt?.ClipboardGetText ? rt.ClipboardGetText() : navigator.clipboard.readText())).trim(); } catch { return ''; }
}

export const openPage = (link: string) => { if (onPhone()) window.open(link, '_blank', 'noopener'); else go().Open(link); };
