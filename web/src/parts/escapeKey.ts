// Escape, whatever a browser calls it. Safari on an iPad gives a hardware keyboard's Escape its own name while a field
// has the focus (UIKeyInputEscape), and a keyboard without the key types it as ⌘. , which arrives as that. Every menu and
// sheet listens for Escape, so one named otherwise is sent again as Escape, from where it was pressed.
export const isEscape = (e: { key: string; code?: string; metaKey?: boolean; ctrlKey?: boolean; altKey?: boolean; shiftKey?: boolean }) =>
  e.key === 'Escape' || e.key === 'Esc' || e.key === 'UIKeyInputEscape' || (e.key === '.' && !!e.metaKey && !e.ctrlKey && !e.altKey && !e.shiftKey);

let listening = false;
export function wireEscape() {
  if (listening) return;
  listening = true;
  window.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' || e.isComposing || !isEscape(e)) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    (e.target || document.body).dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', code: 'Escape', bubbles: true, cancelable: true, composed: true }));
  }, true);
}
