// The browser's own list of suggestions (Safari's contacts, what was typed here before) opens over a field the moment it is
// picked, and covers the form (the owner, Dec 23, on an iPad). So a text field asks for none unless it says which it wants: a
// sign-in's username and password, a code from a message. Every field drawn goes through here, the page's own ones at the start.
import { options, type VNode } from 'preact';

const typedIn = new Set(['', 'text', 'search', 'number', 'email', 'tel', 'url', 'date', 'month']);
const quiet = (kind: string, type: unknown) => kind === 'textarea' || (kind === 'input' && typedIn.has(String(type ?? '').toLowerCase()));

export function noFill(page: Document = document) {
  const was = options.vnode;
  options.vnode = (v: VNode) => {
    if (typeof v.type === 'string') {
      const p = v.props as Record<string, unknown>;
      if (p.autocomplete === undefined && p.autoComplete === undefined && quiet(v.type, p.type)) p.autocomplete = 'off';
    }
    was?.(v);
  };
  for (const f of page.querySelectorAll<HTMLInputElement | HTMLTextAreaElement>('input:not([autocomplete]), textarea:not([autocomplete])')) {
    if (quiet(f.tagName.toLowerCase(), f.getAttribute('type'))) f.setAttribute('autocomplete', 'off');
  }
}
