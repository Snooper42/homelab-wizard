import { render } from 'preact';
import { useState } from 'preact/hooks';
import { AppMark } from '../parts/AppMark';
import { Hover } from '../parts/Hover';
import { Card } from '../parts/Card';
import { type Crumb, Crumbs } from '../parts/Crumbs';
import { brandOf, Mark } from '../finances/Mark';
import { isLibrary, type Offer, ownMedia, shortName, summarize } from './subsMath';

export type { Offer } from './subsMath';

export interface SubscriptionsProps {
  /** Its breadcrumbs: Home, and back to it. */
  trail?: Crumb[];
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
}

const money = (n: number) => '$' + (n >= 100 ? Math.round(n).toLocaleString('en-US') : n.toFixed(2));
/** A year's amount in whole dollars, as every sum here is: "$60", "$1,457". */
const dollars = (n: number) => '$' + Math.round(n).toLocaleString('en-US');

/** A replacement's kind as the page says it: "Library" (your own files played instead of the service's catalog) reads
 * as Your own media. */
const kindWords = (kind: string) => (kind === 'Library' ? 'Your own media' : kind);
/** What a pill means, on hover (Home audit S1: nothing on the page said). */
const kindWhy = (kind: string) => (kind === 'Direct' ? 'The same thing, run at home: it replaces the service outright.'
  : kind === 'Library' ? 'Your own files instead of a streaming catalogue: what you own, or add to it.'
  : 'Does the same job its own way: a feature or two may differ.');
/** Each kind's soft pill, one shape for all three. */
const kindClass = (kind: string) => 'pill subkind ' + (kind === 'Direct' ? 'direct' : kind === 'Library' ? 'own' : 'equivalent');

/** The filters over Replaced now: every replacement, or one kind. */
const kinds: [string, string][] = [['', 'All'], ['Direct', 'Direct'], ['Equivalent', 'Equivalent'], ['Library', 'Your own media']];

/** Your own media counted in the total, kept on this device (off: as Home's yearly figure, which leaves it out). */
const ownKey = 'homelab.subscriptions.countOwn';
const readOwn = () => { try { return localStorage.getItem(ownKey) === 'yes'; } catch { return false; } };

function Tile({ o, p, faded, outOfTotal }: { o: Offer; p: SubscriptionsProps; faded?: boolean; outOfTotal?: boolean }) {
  const name = (id: string) => p.catalog?.apps.find((a) => a.id === id)?.name || id;
  const service = o.replaces.replace(/\s*\(.*\)$/, '');
  return (
    <li class={'subtile' + (faded ? ' faded' : '') + (outOfTotal ? ' outoftotal' : '')} data-kind={o.kind}>
      <div class="subsvc">
        <Mark brand={brandOf(undefined, o.replaces)} name={service} size="lg" auto img={p.logos?.[o.replaces]} />
        <span class="subsvcname"><strong title={o.replaces}>{service}</strong>
          <span class="subpills"><Hover cls={kindClass(o.kind)} label={kindWords(o.kind)} tip={kindWhy(o.kind)} />
            {outOfTotal && <Hover cls="pill subkind out" label="Not in total" tip="Your own media is left out of the total unless Count your own media is on: what you'd pay for the catalogue, not what you pay now." />}</span></span>
      </div>
      <div class="subfoot">
        <button type="button" class="subby" onClick={() => p.open(o.apps[0])}>
          <span class="muted">{faded ? 'Could be' : 'Replaced by'}</span>
          <span class="subapps">{o.apps.map((id) => <span key={id} class="subappname"><AppMark id={id} name={name(id)} icon={p.icons?.[id] || ''} small />{name(id)}</span>)}</span>
        </button>
        <span class="subcost"><span class={'subsave' + (outOfTotal ? ' out' : '')}>{dollars(o.annual)}<span> a year</span></span>
          <span class="subpermonth"><span class="subbig">{money(o.monthly)}</span><span class="muted"> a month</span></span></span>
      </div>
    </li>
  );
}

export function Subscriptions(p: SubscriptionsProps) {
  const [countOwn, setCountOwn] = useState(readOwn);
  const [kind, setKind] = useState('');
  const [cat, setCat] = useState('');
  const s = summarize(p.offers, p.running, p.catalog, countOwn);
  const appName = (id: string) => p.catalog?.apps.find((a) => a.id === id)?.name || id;
  const tones = new Map(s.parts.map((x, i) => [x.id, `var(--cat-${(i % 8) + 1})`]));
  const catOf = (o: Offer) => (isLibrary(o) ? ownMedia.id : p.catalog?.apps.find((a) => a.id === o.apps[0])?.category || 'other');
  const own = s.now.filter(isLibrary);
  const ownYear = own.reduce((t, o) => t + o.annual, 0);
  const shown = s.now.filter((o) => (!kind || o.kind === kind) && (!cat || catOf(o) === cat));
  const catLabel = s.parts.find((x) => x.id === cat)?.label;
  const pickCat = (id: string) => setCat((c) => (c === id ? '' : id));
  const toggleOwn = () => {
    const next = !countOwn;
    setCountOwn(next);
    if (!next && cat === ownMedia.id) setCat('');
    try { localStorage.setItem(ownKey, next ? 'yes' : 'no'); } catch { /* not kept: off again next time */ }
  };
  const top = s.couldList.slice(0, 3);
  return (
    <div class="subpage">
      {p.trail && <Crumbs trail={p.trail} here="Subscriptions" />}
      <div class="row header"><div><h1>Subscriptions</h1></div></div>
      <Card kind="subhero" id="subHero">
        {p.offers ? <>
          <div class="subherofig"><span class="subheroyear">{dollars(s.year)}</span><span class="subherounit"> a year</span></div>
          <div class="subheromonth">{money(s.month)} a month, a year's worth over 12</div>
          <p class="muted subherowhy">{s.year > 0 ? `Saved by ${s.counted.length} of your apps running at home instead of paid subscriptions${countOwn || !own.length ? '' : `; your own media (${dollars(ownYear)} a year) isn't counted`}.` : 'None of your apps replaces a paid service yet.'}</p>
        </> : <p class="muted">Reading the prices…</p>}
      </Card>
      <div class="subtop">
        <Card kind="subcard" id="subWhere">
          <div class="anthead"><h2>Where it comes from</h2>
            {own.length > 0 && <label class="subown"><input type="checkbox" checked={countOwn} onChange={toggleOwn} />Count your own media</label>}</div>
          {s.year > 0 ? <>
            <div class="subbar" role="group" aria-label="Where the saving comes from: each kind of app's share">{s.parts.map((x) => (
              <button type="button" key={x.id} class={'subseg' + (cat === x.id ? ' on' : '')} aria-pressed={cat === x.id} style={{ width: `${(100 * x.n) / s.year}%`, background: tones.get(x.id) }}
                aria-label={`${x.label}: ${dollars(x.n)} a year`} title={`${x.label}: ${dollars(x.n)} a year`} onClick={() => pickCat(x.id)} />
            ))}</div>
            <ul class="sublegend">{s.parts.map((x) => (
              <li key={x.id}><button type="button" class={'sublegendbtn' + (cat === x.id ? ' on' : '')} aria-pressed={cat === x.id} onClick={() => pickCat(x.id)}>
                <i style={{ background: tones.get(x.id) }} />{x.label}<strong>{dollars(x.n)}</strong></button></li>
            ))}</ul>
          </> : <p class="muted">None of your apps replaces a paid service yet.</p>}
        </Card>
        <Card kind="subcard" id="subCould">
          <div class="anthead"><h2>Could save {dollars(s.could)} more a year</h2></div>
          <ul class="subnext">{top.map((o) => (
            <li key={o.replaces + o.apps.join()}><button type="button" class="subapp" onClick={() => p.open(o.apps[0])} title={`${o.replaces}: ${o.apps.map(appName).join(' + ')} would replace it`}>
              <span class="sublogos" aria-hidden="true"><AppMark id={o.apps[0]} name={appName(o.apps[0])} icon={p.icons?.[o.apps[0]] || ''} small /></span>
              <span class="subnames"><strong>{o.apps.map(appName).join(' + ')}</strong><span class="muted">{shortName(o.replaces)}</span></span>
              <span class="subprice"><strong>{dollars(o.annual)}</strong></span>
              <svg class="subgo" viewBox="0 0 24 24" aria-hidden="true"><path d="M9 6l6 6-6 6" /></svg>
            </button></li>
          ))}</ul>
          {s.more.length > top.length && <button type="button" class="linkbtn subseeall" onClick={() => document.getElementById('subMore')?.scrollIntoView({ block: 'start', behavior: 'smooth' })}>
            See all {s.more.length} apps →</button>}
        </Card>
      </div>
      <Card kind="subcard" id="subNow">
        <div class="anthead"><h2>Replaced now <span class="n">{s.now.length}</span></h2></div>
        {s.now.length > 0 && <div class="subfilters" role="group" aria-label="Show">
          {kinds.filter(([k]) => !k || s.now.some((o) => o.kind === k)).map(([k, label]) => (
            <button type="button" key={k || 'all'} class={'subfilter' + (kind === k ? ' on' : '')} aria-pressed={kind === k} onClick={() => setKind(k)}>
              {label}<span class="n">{k ? s.now.filter((o) => o.kind === k).length : s.now.length}</span></button>
          ))}
          {catLabel && <button type="button" class="subfilter on subcatchip" aria-label={`Showing ${catLabel} only: show every kind of app`} onClick={() => setCat('')}>{catLabel} ×</button>}
        </div>}
        {s.now.length ? (shown.length
          ? <ul class="subtiles">{shown.map((o) => <Tile key={o.replaces + o.apps.join()} o={o} p={p} outOfTotal={!countOwn && isLibrary(o)} />)}</ul>
          : <p class="muted">None of these.</p>)
          : <p class="muted">None of your apps replaces a paid service yet.</p>}
      </Card>
      {s.more.length > 0 && <Card kind="subcard" id="subMore">
        <h2>Could replace too <span class="n">{s.more.length}</span></h2>
        <ul class="subtiles">{s.more.map((o) => <Tile key={o.replaces + o.apps.join()} o={o} p={p} faded />)}</ul>
      </Card>}
    </div>
  );
}

export const mountSubscriptions = (el: Element, p: SubscriptionsProps | null) => render(p && <Subscriptions {...p} />, el);
