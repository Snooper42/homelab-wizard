// The sidebar's list fades where more of it waits past an edge (the owner, Dec 21: "Media automation" was sliced in half
// above Settings). data-more on the box says which edges: "above", "below", "above below", or none when all of it shows.
export function fadeMore(box: HTMLElement) {
  const mark = () => {
    const past = box.scrollHeight - box.clientHeight;
    const more = [box.scrollTop > 2 && 'above', past - box.scrollTop > 2 && 'below'].filter(Boolean).join(' ');
    if ((box.dataset.more || '') !== more) box.dataset.more = more;
  };
  box.addEventListener('scroll', mark, { passive: true });
  // The window's height moves the box; a menu that folds, or another section's, moves what is in it.
  const sizes = new ResizeObserver(mark);
  sizes.observe(box);
  for (const part of box.children) sizes.observe(part);
  mark();
  // The row of the page you're on is never the one in the fade: in a short window, or an iPhone held sideways, Alerts was
  // open with its row half gone. Only when the page changes: a list scrolled by hand stays where it is.
  let at = '';
  const follow = () => {
    const row = [...box.querySelectorAll<HTMLElement>('[aria-current="page"], .pagebtn.active')].find((r) => r.offsetParent), key = row?.dataset.key || row?.dataset.page || '';
    if (!row || key === at) return;
    at = key;
    if (box.scrollHeight - box.clientHeight > 2) row.scrollIntoView({ block: 'nearest' });
  };
  new MutationObserver(follow).observe(box, { subtree: true, childList: true, attributes: true, attributeFilter: ['aria-current', 'class', 'hidden'] });
  follow();
}
