import { render } from '../parts/guard';
import { useState } from 'preact/hooks';
import { AppMark } from '../parts/AppMark';
import { Hover } from '../parts/Hover';
import { Card } from '../parts/Card';
import { Segmented } from '../parts/Segmented';
import { dayShort, isoDay } from '../finances/money';
import { brandOf, Mark } from '../finances/Mark';
import { brands, settledMark } from '../finances/logos';
import { catLabel } from '../choose/InstallSheet';
import { useStill } from './still';
import { freeGroups, type FreeOffer, isLibrary, markName, type Offer, ownMedia, savedSoFar, shortName, summarize } from './subsMath';

export type { FreeOffer, Offer } from './subsMath';

export interface SubscriptionsProps {
  offers: Offer[] | null;
  /** The apps running now, by ID. */
  running: Set<string>;
  catalog: api.Catalog | null;
  icons?: Record<string, string>;
  /** The yearly saving each day, as the nightly backup recorded it. */
  history: savings.Point[];
  /** Opens an app's page (installed) or its page to add. */
  open: (id: string) => void;
  /** Each service's real logo kept on the computer (SubscriptionLogos), by the service as Savings.md names it. */
  logos?: Record<string, string>;
  /** The paid programs a free one on this computer can stand in for; null when the computer doesn't send them. */
  free?: FreeOffer[] | null;
  /** Ticks one; absent where this device only looks. */
  setFree?: (replaces: string, used: boolean) => void;
  /** Opens a program's source page in the browser. */
  link?: (url: string) => void;
}
/** The free programs' share of the total. */
const onComputer = 'computer';

const money = (n: number) => '$' + (n >= 100 ? Math.round(n).toLocaleString('en-US') : n.toFixed(2));
/** A year's amount in whole dollars, as every sum here is: "$60", "$1,457". */
const dollars = (n: number) => '$' + Math.round(n).toLocaleString('en-US');

/** A replacement's kind as the page says it: "Library" (your own files played instead of the service's catalog) reads
 * as Your own media. */
const kindWords = (kind: string) => (kind === 'Library' ? 'Your own media' : kind);
/** What a pill means, on hover (Home audit S1: nothing on the page said). */
const kindWhy = (kind: string) => (kind === 'Direct' ? 'The same thing, at home: replaces the service outright'
  : kind === 'Library' ? 'Your own files instead of a streaming catalogue'
  : 'Does the same job its own way');
/** Each kind's soft pill, one shape for all three. */
const kindClass = (kind: string) => 'pill subkind ' + (kind === 'Direct' ? 'direct' : kind === 'Library' ? 'own' : 'equivalent');

/** The filters over Replaced: every replacement, or one kind. */
const kinds: [string, string][] = [['', 'All'], ['Direct', 'Direct'], ['Equivalent', 'Equivalent'], ['Library', 'Your own media']];

/** Your own media counted in the total, kept on this device (off: as Home's yearly figure, which leaves it out). */
const ownKey = 'homelab.subscriptions.countOwn';
const readOwn = () => { try { return localStorage.getItem(ownKey) === 'yes'; } catch { return false; } };
/** Yearly or Monthly, kept on this device (never .env): every figure on the page in one of the two. */
const periodKey = 'homelab.subscriptions.period';
type Period = 'year' | 'month';
const readPeriod = (): Period => { try { return localStorage.getItem(periodKey) === 'month' ? 'month' : 'year'; } catch { return 'year'; } };

/** A colour for each share of the bar, none repeated: the eight category colours, then four more. */
const tones = ['var(--cat-1)', 'var(--cat-2)', 'var(--cat-3)', 'var(--cat-4)', 'var(--cat-5)', 'var(--cat-6)', 'var(--cat-7)', 'var(--cat-8)', 'var(--cyan)', 'var(--sky)', 'var(--slate)', 'var(--yellow)'];

/** One service as one row, the same height whatever it is: its mark and name, its kind, the apps, and one price. */
function Row({ o, p, rate, could, outOfTotal }: { o: Offer; p: SubscriptionsProps; rate: (o: Offer) => string; could?: boolean; outOfTotal?: boolean }) {
  const name = (id: string) => p.catalog?.apps.find((a) => a.id === id)?.name || id;
  const service = shortName(o.replaces);
  const brand = brandOf(undefined, o.replaces);
  const plans = `${money(o.monthly)} a month · ${dollars(o.annual)} a year`;
  return (
    <li class={'subrow' + (could ? ' could' : '') + (outOfTotal ? ' outoftotal' : '')} data-kind={o.kind}>
      <button type="button" class="subrowbtn" onClick={() => p.open(o.apps[0])} aria-label={`${service}: ${could ? 'add' : 'open'} ${o.apps.map(name).join(' and ')}`}>
        {/* A drawn logo shows as drawn; a downloaded picture only where there is none. */}
        <Mark brand={brand} name={markName(o.replaces)} size="sm" auto img={brand && settledMark(brands[brand]) ? undefined : p.logos?.[o.replaces]} />
        <span class="subsvcname"><strong title={o.replaces}>{service}</strong></span>
        <span class="subpills" onClick={(e) => e.stopPropagation()}><Hover cls={kindClass(o.kind)} label={kindWords(o.kind)} tip={kindWhy(o.kind)} /></span>
        <span class="subapps">{o.apps.map((id) => <span key={id} class="subappname" title={name(id)}><AppMark id={id} name={name(id)} icon={p.icons?.[id] || ''} small /><span class="subappword">{name(id)}</span></span>)}</span>
        <span class={'subprice' + (outOfTotal ? ' out' : '')} title={outOfTotal ? `Not in total: only with Include media · ${plans}` : plans}>{rate(o)}</span>
        <svg class="subgo" viewBox="0 0 24 24" aria-hidden="true"><path d="M9 6l6 6-6 6" /></svg>
      </button>
    </li>
  );
}

/** One paid program: ticked when a free one stands in for it, each free one a link to its source, and the price. */
function FreeRow({ f, p, amount }: { f: FreeOffer; p: SubscriptionsProps; amount: (year: number) => string }) {
  const name = f.replaces.replace(/\s*\(.*\)$/, '');
  return (
    <li class={'subrow subfree' + (f.used ? '' : ' could')} data-used={f.used}>
      <label class="subfreepaid" title={f.replaces}>
        <input type="checkbox" checked={f.used} disabled={!p.setFree} aria-label={`${name}: replaced`} onChange={(e) => p.setFree?.(f.replaces, e.currentTarget.checked)} />
        <Mark brand={brandOf(undefined, f.group === 'Adobe' ? `Adobe ${name}` : name) || brandOf(undefined, markName(name))} name={markName(f.replaces)} size="sm" auto />
        <strong>{name}</strong>
      </label>
      <span class="subapps">{f.apps.map((a) => <button type="button" key={a.name} class="subappname sublink" title={`${a.here ? 'Installed · ' : ''}${a.url.replace('https://', '')}`} aria-label={`${a.name}: source code`} onClick={() => p.link?.(a.url)}>
        <Mark brand={brandOf(undefined, a.name)} name={a.name} size="sm" auto /><span>{a.name}</span></button>)}</span>
      <span class="subprice" title={`${money(f.monthly)} a month · ${dollars(f.annual)} a year`}>{amount(f.annual)}</span>
    </li>
  );
}

export function Subscriptions(p: SubscriptionsProps) {
  const [countOwn, setCountOwn] = useState(readOwn);
  const [period, setPeriodNow] = useState<Period>(readPeriod);
  const [tab, setTab] = useState<'now' | 'could' | 'free'>('now');
  const [kind, setKind] = useState('');
  const [cat, setCat] = useState('');
  const page = useStill(`${tab} ${kind} ${cat}`);
  const s = summarize(p.offers, p.running, p.catalog, countOwn);
  const free = p.free || [], groups = freeGroups(free), used = free.filter((f) => f.used).length;
  const freeSaved = groups.reduce((t, g) => t + g.year, 0);
  if (freeSaved > 0) { s.year += freeSaved; s.parts = [...s.parts, { id: onComputer, label: 'Free software', n: freeSaved }].sort((x, y) => y.n - x.n); }
  const saving = s.counted.length + used;
  const appName = (id: string) => p.catalog?.apps.find((a) => a.id === id)?.name || id;
  const tone = new Map(s.parts.map((x, i) => [x.id, tones[i % tones.length]]));
  const label = (x: { id: string; label: string }) => catLabel(x.id, x.label);
  const catOf = (o: Offer) => (isLibrary(o) ? ownMedia.id : p.catalog?.apps.find((a) => a.id === o.apps[0])?.category || 'other');
  const own = s.now.filter(isLibrary);
  const shown = s.now.filter((o) => (!kind || o.kind === kind) && (!cat || catOf(o) === cat));
  const picked = s.parts.find((x) => x.id === cat);
  const pickCat = (id: string) => { if (id === onComputer) { setCat(''); setTab('free'); return; } setTab('now'); setCat((c) => (c === id ? '' : id)); };
  // One figure per thing, in the period picked: a year in whole dollars, a month (a twelfth of it) with its cents.
  const amount = (year: number) => (period === 'year' ? dollars(year) : money(year / 12));
  const unit = period === 'year' ? 'a year' : 'a month';
  const rate = (o: Offer) => amount(o.annual);
  const setPeriod = (v: Period) => { setPeriodNow(v); try { localStorage.setItem(periodKey, v); } catch { /* for now only */ } };
  const toggleOwn = () => {
    const next = !countOwn;
    setCountOwn(next);
    if (!next && cat === ownMedia.id) setCat('');
    try { localStorage.setItem(ownKey, next ? 'yes' : 'no'); } catch { /* not kept: off again next time */ }
  };
  const sofar = savedSoFar(p.history || [], countOwn, isoDay(new Date()));
  const top = s.couldList.slice(0, 3);
  return (
    <div class="subpage" ref={page}>
      <div class="row header"><div><h1>Subscriptions</h1></div>
        <span id="subPeriod"><Segmented label="Show each price" value={period} pick={(v) => setPeriod(v as Period)} options={[['year', 'Yearly'], ['month', 'Monthly']]} /></span></div>
      <div class="subtop">
        {/* One card, the figure over its shares: the two side by side left Saved half empty (the owner, Dec 23). */}
        <Card kind="subcard subhero" id="subHero">
          {p.offers ? <>
            <div class="anthead"><h2>Saved</h2><span class="muted">{saving} replaced</span></div>
            <div class="subheroline">
              <div class="subherofig"><span class="subheroyear">{amount(s.year)}</span><span class="subherounit"> {unit}</span></div>
              {own.length > 0 && <label class="subown"><input type="checkbox" checked={countOwn} onChange={toggleOwn} />Include media</label>}
            </div>
            {sofar && sofar.total >= 1 && <p class="muted subsofar">{dollars(sofar.total)} {sofar.since ? `since ${dayShort(sofar.since)}` : 'in the last year'}</p>}
            {s.year > 0 && <div id="subWhere">
              <div class="subbar" role="group" aria-label="Each category's share">{s.parts.map((x) => (
                <button type="button" key={x.id} class={'subseg' + (cat === x.id ? ' on' : '')} aria-pressed={cat === x.id} style={{ width: `${(100 * x.n) / s.year}%`, background: tone.get(x.id) }}
                  aria-label={`${label(x)}: ${amount(x.n)} ${unit}`} title={`${label(x)}: ${amount(x.n)} ${unit}`} onClick={() => pickCat(x.id)} />
              ))}</div>
              <ul class="sublegend">{s.parts.map((x) => (
                <li key={x.id}><button type="button" class={'sublegendbtn' + (cat === x.id ? ' on' : '')} aria-pressed={cat === x.id} onClick={() => pickCat(x.id)}>
                  <i style={{ background: tone.get(x.id) }} />{label(x)}<strong>{amount(x.n)}</strong></button></li>
              ))}</ul>
            </div>}
          </> : <p class="muted">Reading the prices…</p>}
        </Card>
        {s.couldList.length > 0 && <Card kind="subcard" id="subCould">
          <div class="anthead"><h2>Could save</h2><span class="muted">{amount(s.could)} {unit}</span></div>
          <ul class="subnext">{top.map((o) => (
            <li key={o.replaces + o.apps.join()}><button type="button" class="subapp" onClick={() => p.open(o.apps[0])} title={o.replaces}>
              <span class="sublogos" aria-hidden="true"><AppMark id={o.apps[0]} name={appName(o.apps[0])} icon={p.icons?.[o.apps[0]] || ''} small /></span>
              <span class="subnames"><strong>{o.apps.map(appName).join(' + ')}</strong><span class="muted">{shortName(o.replaces)}</span></span>
              <span class="subprice"><strong>{rate(o)}</strong></span>
              <svg class="subgo" viewBox="0 0 24 24" aria-hidden="true"><path d="M9 6l6 6-6 6" /></svg>
            </button></li>
          ))}</ul>
          {s.more.length > top.length && <button type="button" class="linkbtn subseeall" onClick={() => { setTab('could'); document.getElementById('subNow')?.scrollIntoView({ block: 'start', behavior: 'smooth' }); }}>
            See all {s.more.length} apps ›</button>}
        </Card>}
      </div>
      <Card kind="subcard" id="subNow">
        <div class="anthead">
          <div class="subtabs" role="tablist" aria-label="Services">
            <button type="button" role="tab" id="subTabNow" aria-selected={tab === 'now'} class={'subtab' + (tab === 'now' ? ' on' : '')} onClick={() => setTab('now')}>Replaced <span class="n">{s.now.length}</span></button>
            {s.more.length > 0 && <button type="button" role="tab" id="subTabCould" aria-selected={tab === 'could'} class={'subtab' + (tab === 'could' ? ' on' : '')} onClick={() => setTab('could')}>Could replace <span class="n">{s.more.length}</span></button>}
            {free.length > 0 && <button type="button" role="tab" id="subTabFree" aria-selected={tab === 'free'} class={'subtab' + (tab === 'free' ? ' on' : '')} onClick={() => setTab('free')}>Free software <span class="n">{used}</span></button>}
          </div>
          {tab === 'now' && s.now.length > 0 && <div class="subfilters" role="group" aria-label="Show">
            {kinds.filter(([k]) => !k || s.now.some((o) => o.kind === k)).map(([k, word]) => (
              <button type="button" key={k || 'all'} class={'subfilter' + (kind === k ? ' on' : '')} aria-pressed={kind === k} onClick={() => setKind(k)}>
                {word}<span class="n">{k ? s.now.filter((o) => o.kind === k).length : s.now.length}</span></button>
            ))}
            {picked && <button type="button" class="subfilter on subcatchip" aria-label={`Showing ${label(picked)} only: show all`} onClick={() => setCat('')}>{label(picked)} ×</button>}
          </div>}
        </div>
        {tab === 'free' ? <div role="tabpanel" aria-labelledby="subTabFree">{groups.map((g) => (
          <section key={g.label} class="subgroup" aria-label={g.label}>
            <h3>{g.label}{g.year > 0 && <span class="n" title={g.label === 'Adobe' ? 'Never more than Creative Cloud' : undefined}>{amount(g.year)}</span>}</h3>
            <ul class="subrows">{g.rows.map((f) => <FreeRow key={f.replaces} f={f} p={p} amount={amount} />)}</ul>
          </section>))}</div>
          : tab === 'now'
          ? (s.now.length ? (shown.length
            ? <ul class="subrows" role="tabpanel" aria-labelledby="subTabNow">{shown.map((o) => <Row key={o.replaces + o.apps.join()} o={o} p={p} rate={rate} outOfTotal={!countOwn && isLibrary(o)} />)}</ul>
            : <p class="muted">None</p>)
            : <p class="muted">None yet</p>)
          : <ul class="subrows" role="tabpanel" aria-labelledby="subTabCould">{s.more.map((o) => <Row key={o.replaces + o.apps.join()} o={o} p={p} rate={rate} could />)}</ul>}
      </Card>
    </div>
  );
}

export const mountSubscriptions = (el: Element, p: SubscriptionsProps | null) => render(p && <Subscriptions {...p} />, el);
