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
}
