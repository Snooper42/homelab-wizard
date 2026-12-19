import { render } from '../parts/guard';
import { useEffect, useState } from 'preact/hooks';
import { dayText } from '../format';

export interface ReleaseNotesProps {
  name: string;
  /** The version it runs, as its image says (versionOf), for when the releases can't say. */
  version?: string;
  load: () => Promise<releases.Preview>;
  onUpdate: () => void;
  onCancel: () => void;
  open: (url: string) => void;
}

/** What it runs and what updating brings, as values (the owner, Dec 18: no sentences), and why, for its hover. */
export function facts(p: releases.Preview, version = ''): { now: string; label: string; newest: string; tone: string; why: string } {
  const n = p.releases.length, now = p.running || version || 'Unknown';
  if (!p.repo) return { now, label: 'Release notes', newest: 'None published', tone: '', why: 'Its image does not say where its releases are published: Update pulls its newest image.' };
  if (p.placed && n === 0) return { now, label: 'Newest', newest: 'Up to date', tone: 'ok', why: "Update pulls this release's newest build." };
  if (n === 0) return { now, label: 'Newest', newest: 'No releases published', tone: '', why: '' };
  if (!p.placed) return { now, label: 'Newest', newest: p.releases[0].tag, tone: '', why: p.running ? '' : 'Its image does not say which version it runs now.' };
  return { now, label: 'Newest', newest: p.releases[0].tag + (n > 1 ? ` · ${n} releases` : ''), tone: 'warn', why: '' };
}

const day = (when: string) => {
  const d = new Date(when);
  return isNaN(d.getTime()) || d.getFullYear() < 2000 ? '' : dayText(d, { day: 'numeric', month: 'short', year: 'numeric' });
};

export function ReleaseNotes({ version, load, onUpdate, onCancel, open }: ReleaseNotesProps) {
  const [preview, setPreview] = useState<releases.Preview | null>(null);
  const [problem, setProblem] = useState('');
  useEffect(() => {
    let live = true;
    load().then((p) => live && setPreview(p), (e) => live && setProblem(String(e?.message || e)));
    return () => { live = false; };
  }, []);
  const shown = preview?.releases.slice(0, 5) || [];
  const f = preview ? facts(preview, version) : null;
  return (
    <div class="notes">
      <dl class="notesfacts">
        <div><dt>Now</dt><dd id="notesNow">{f ? f.now : version || '…'}</dd></div>
        {problem
          ? <div><dt>Release notes</dt><dd id="notesNewest" class="muted" title={problem}>Unavailable</dd></div>
          : <div><dt>{f?.label || 'Newest'}</dt><dd id="notesNewest" class={f?.tone || 'muted'} title={f?.why || undefined}>{f ? f.newest : 'Checking…'}</dd></div>}
      </dl>
      {shown.map((r) => (
        <section class="release" key={r.tag}>
          <div class="row">
            <strong>{r.tag}{r.name ? ` — ${r.name}` : ''}</strong>
            <span class="muted">{day(r.when)}</span>
          </div>
          {r.notes && <pre>{r.notes}</pre>}
          <a href="#" onClick={(e) => { e.preventDefault(); open(r.url); }}>Full notes</a>
        </section>
      ))}
      {preview && preview.releases.length > shown.length && preview.page && (
        <p class="muted"><a href="#" onClick={(e) => { e.preventDefault(); open(preview.page!); }}>All releases</a> · {preview.releases.length - shown.length} more</p>
      )}
      <div class="actions">
        <button class="primary small" onClick={onUpdate}>Update</button>
        <button class="small" onClick={onCancel}>Cancel</button>
      </div>
    </div>
  );
}

export function mountReleaseNotes(el: Element, props: ReleaseNotesProps) { render(<ReleaseNotes {...props} />, el); }
