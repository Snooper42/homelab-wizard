/** How long it's been up, as a tile says it: "Up 6 days". */
export function upFor(since: string, now = Date.now()): string {
  const mins = Math.max(0, Math.round((now - new Date(since).getTime()) / 60000)), hours = Math.round(mins / 60);
  return mins < 2 ? 'Up a minute' : mins < 60 ? `Up ${mins} min` : hours < 48 ? `Up ${hours} ${hours === 1 ? 'hour' : 'hours'}` : `Up ${Math.round(hours / 24)} days`;
}
