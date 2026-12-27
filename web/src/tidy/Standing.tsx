// What a section's tab says while its folder isn't there: Not set up, Drive not plugged in, or Folder not found.
import { Card } from '../parts/Card';
import { Hover } from '../parts/Hover';
import type { TidyActions } from './types';
import { folderOf, names, standing } from './words';
import { HideButton, OnHost } from './shared';
import { remote } from '../core';

/** What comes with a section that's never been set up: an app that makes its folder. */
const comesWith: Record<string, string> = { comics: 'Its folder comes with Komga or Kavita', games: 'Its folder comes with RomM', podcasts: 'Its folder comes with Audiobookshelf' };

/** A few words and the folder; the why behind ⓘ (CLAUDE.md, Say little). Nothing in a library that's away is taken as gone. */
export function Standing({ d, kind, act }: { d: library.TidyUp; kind: string; act: TidyActions }) {
  const l = folderOf(d, kind), word = standing(d, kind);
  if (!l || !word) return null;
  const tip = word === 'Not set up' ? comesWith[kind] || 'No folder yet, and nothing has run.'
    : word === 'Drive not plugged in' ? "Nothing here runs until it's back. Nothing in it is taken as gone."
    : "Its drive is plugged in: moved or renamed? Nothing here runs until it's found.";
  return (
    <Card kind="notice tidystanding" role="status">
      <strong>{names[kind]}: {word.toLowerCase()}<Hover label="" cls="helptip tidyhint" lazy tip={tip} /></strong>
      <span class="muted">{l.folder}</span>
      <span class="tidystandingacts">
        {(word !== 'Drive not plugged in' || d.neverHere) && (remote() ? <OnHost what={word === 'Folder not found' ? 'Choose another' : 'Choose folder'} /> : <button type="button" class="btn small" onClick={() => act.places(true)}>{word === 'Folder not found' ? 'Choose another…' : 'Choose folder…'}</button>)}
        <HideButton kind={kind} inUse={l.inUse} act={act} />
      </span>
    </Card>
  );
}
