// The page's stylesheet in parts (web/src/styles/NN-area.css), joined in
// order into web/dist/style.css by web/build.mjs. CSS reads top to bottom,
// so the number is a part's place, and an area has several: a rule of one
// may lean on another's before it. A new rule goes in its own area's last
// part. The two lanes (CLAUDE.md) each edit their own areas' files.
import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

export const stylesDir = join(dirname(fileURLToPath(import.meta.url)), 'src', 'styles');
export const areas = ['shared', 'home', 'store', 'setup', 'settings', 'backups', 'mirror', 'library', 'finances'];

/** The parts in order: [{ name, text }]. Throws on a part that would break the ones after it. */
export function styleParts(dir = stylesDir) {
  const seen = new Set();
  return readdirSync(dir).filter((f) => !f.startsWith('.')).sort().map((name) => {
    const m = /^(\d\d)-([a-z]+)\.css$/.exec(name);
    if (!m || !areas.includes(m[2])) throw new Error(`web/src/styles/${name}: name it NN-area.css, the area one of ${areas.join(', ')}`);
    if (seen.has(m[1])) throw new Error(`web/src/styles/${name}: another part has the number ${m[1]}, so their order isn't set`);
    seen.add(m[1]);
    const text = readFileSync(join(dir, name), 'utf8');
    if (!text.endsWith('\n')) throw new Error(`web/src/styles/${name}: end it with a new line, or the next part joins its last rule`);
    const open = unclosed(text);
    if (open) throw new Error(`web/src/styles/${name}: ${open}`);
    return { name, text };
  });
}

/** web/dist/style.css: every part, as it is, one after another. */
export const joinStyles = (dir) => styleParts(dir).map((p) => p.text).join('');

/** What a part leaves open, which would swallow the next one's rules; '' when nothing. */
function unclosed(text) {
  let depth = 0;
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (c === '/' && text[i + 1] === '*') {
      const end = text.indexOf('*/', i + 2);
      if (end < 0) return 'a comment is never closed';
      i = end + 1;
    } else if (c === '"' || c === "'") {
      let j = i + 1;
      while (j < text.length && text[j] !== c) j += text[j] === '\\' ? 2 : 1;
      if (j >= text.length) return 'a string is never closed';
      i = j;
    } else if (c === '{') depth++;
    else if (c === '}' && --depth < 0) return 'a } closes nothing';
  }
  return depth ? 'a { is never closed' : '';
}
