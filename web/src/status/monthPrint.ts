// The month as a page of its own that prints itself (a browser's Save as PDF makes the file).
import { dollars } from '../format';
import { backupLines, downText, monthLabel, passedText } from './MonthPage';

const esc = (s: string) => s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]!);

export function monthPrint(r: monthly.Report, nameOf: (id: string) => string): string {
  const rows = (list: [string, string][]) => `<table>${list.map(([a, b]) => `<tr><th scope="row">${esc(a)}</th><td>${esc(b)}</td></tr>`).join('')}</table>`;
  const part = (title: string, list: [string, string][]) => (list.length ? `<h2>${title}</h2>${rows(list)}` : '');
  const title = `Homelab, ${monthLabel(r.month)}`;
  return `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>${esc(title)}</title>
<style>
body { font: 13px/1.45 -apple-system, "Segoe UI", system-ui, sans-serif; color: #111; margin: 32px; }
h1 { font-size: 20px; margin: 0 0 18px; } h2 { font-size: 15px; margin: 26px 0 8px; }
table { width: 100%; border-collapse: collapse; } th, td { text-align: left; vertical-align: top; padding: 6px 8px; border-bottom: 1px solid #ddd; }
th { font-weight: 500; } td { text-align: right; font-variant-numeric: tabular-nums; }
@media print { body { margin: 0; } @page { margin: 16mm; } }
</style></head>
<body onload="print()">
<h1>${esc(title)}</h1>
${part('Up', [...(r.checks ? [['Checks passed', `${passedText(r.passed)}%`] as [string, string]] : []), ...(r.days < r.of ? [['Days on record', `${r.days} of ${r.of}`] as [string, string]] : []), ...r.down.map((d): [string, string] => [d.name, `${downText(d.minutes)} down`])])}
${part('Backups', r.nights + r.nightsFailed + r.tests + r.testsFailed ? backupLines(r).map((l): [string, string] => [l.title, l.end]) : [])}
${part('Updates', [...(r.updates ? [['Updates', String(r.updates)], ['Apps', r.updated.map(nameOf).join(', ')]] as [string, string][] : []), ...(r.undone.length ? [['Put back', r.undone.map(nameOf).join(', ')] as [string, string]] : []), ...(r.healed ? [['Restarted after it stopped answering', String(r.healed)] as [string, string]] : [])])}
${part('Saved', r.saved >= 1 ? [['Instead of subscriptions', dollars(r.saved)]] : [])}
</body></html>
`;
}
