import { useEffect, useState } from 'preact/hooks';
import { cleanPayee } from './payees';
import { knownShape, type Shape, shapeOf } from './logoShape';
import { alike } from './importData';
import { brands, settledMark } from './logos';
import { kindHueOf } from './hues';

/** Feather-style icons for kinds of accounts and payments (24 by 24 strokes). */
const kindIcons: Record<string, string> = {
  checking: 'M3 21h18M5 21V10l7-6 7 6v11M9 21v-6h6v6',
  savings: 'M12 3v12M7 10l5 5 5-5M4 21h16',
  card: 'M2 6h20v12H2zM2 10h20M6 15h4',
  cards: 'M2 6h20v12H2zM2 10h20M6 15h4',
  investment: 'M3 17l6-6 4 4 8-8M15 7h6v6',
  retirement: 'M6 2h12M6 22h12M7 2c0 6 10 6 10 10S7 16 7 22M17 2c0 6-10 6-10 10s10 4 10 10',
  loan: 'M9 14 4 9l5-5M4 9h11a5 5 0 0 1 0 10h-3',
  loans: 'M22 9 12 4 2 9l10 5 10-5zM6 11v5c3 2 9 2 12 0v-5',
  home: 'M3 10.5 12 3l9 7.5V20a1 1 0 0 1-1 1h-5v-6H9v6H4a1 1 0 0 1-1-1z',
  car: 'M5 17H3v-5l2.5-5h13l2.5 5v5h-2M7 17a2 2 0 1 0 4 0 2 2 0 1 0-4 0M13 17a2 2 0 1 0 4 0 2 2 0 1 0-4 0M3 12h18',
  utilities: 'M13 2 4 14h7l-1 8 9-12h-7z',
  subscriptions: 'M17 2l4 4-4 4M3 11V9a3 3 0 0 1 3-3h15M7 22l-4-4 4-4M21 13v2a3 3 0 0 1-3 3H3',
  spending: 'M3 3h2l2.5 12h11L21 7H6.5M9 20h.01M18 20h.01',
  collectible: 'M6 3h12l4 6-10 12L2 9zM11 3 8 9l4 12 4-12-3-6M2 9h20',
  other: 'M21 8l-9-5-9 5v8l9 5 9-5zM3 8l9 5 9-5M12 13v8',
  month: 'M3 5h18v16H3zM3 10h18M8 2v5M16 2v5',
  clock: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 7v5l3 2',
  // What a payment is for, read from its name when no brand is.
  streaming: 'M2 7h20v13H2zM7 2l5 5 5-5',
  music: 'M9 18V5l12-2v13M9 18a3 3 0 1 1-6 0 3 3 0 0 1 6 0zM21 16a3 3 0 1 1-6 0 3 3 0 0 1 6 0z',
  gaming: 'M6 12h4M8 10v4M15 13h.01M18 11h.01M7 6h10a5 5 0 0 1 5 5v2a5 5 0 0 1-9 3h-2a5 5 0 0 1-9-3v-2a5 5 0 0 1 5-5z',
  news: 'M4 4h13v16H6a2 2 0 0 1-2-2zM17 8h3v10a2 2 0 0 1-2 2M8 8h5M8 12h5M8 16h5',
  fitness: 'M6 6v12M3 9v6M18 6v12M21 9v6M6 12h12',
  cloud: 'M17.5 19H8a6 6 0 1 1 5.7-7.9A4.5 4.5 0 1 1 17.5 19z',
  software: 'M4 5h16v11H4zM2 20h20M10 9l-2 2 2 2M14 9l2 2-2 2',
  food: 'M7 2v20M4 2v5a3 3 0 0 0 6 0V2M17 22V2c-2.5 1-4 4-4 9h4',
  phone: 'M7 2h10v20H7zM11 18h2',
  internet: 'M2 9a15 15 0 0 1 20 0M5 12.5a10 10 0 0 1 14 0M8.5 16a5 5 0 0 1 7 0M12 19.5h.01',
  water: 'M12 3s-6 6.5-6 11a6 6 0 0 0 12 0c0-4.5-6-11-6-11z',
  heat: 'M12 22a6 6 0 0 0 6-6c0-5-6-8-6-14-2 4-6 7-6 14a6 6 0 0 0 6 6z',
  insurance: 'M12 2 4 5v6c0 5 3.5 9 8 11 4.5-2 8-6 8-11V5z',
  trash: 'M3 6h18M8 6V3h8v3M6 6l1 15h10l1-15',
  health: 'M20.8 4.6a5.5 5.5 0 0 0-7.8 0L12 5.7l-1-1.1a5.5 5.5 0 0 0-7.8 7.8L12 21l8.8-8.6a5.5 5.5 0 0 0 0-7.8z',
  school: 'M4 19.5A2.5 2.5 0 0 1 6.5 17H20V3H6.5A2.5 2.5 0 0 0 4 5.5zM4 19.5A2.5 2.5 0 0 0 6.5 22H20v-5',
  trip: 'M17.8 19.2 16 11l3.5-3.5C21 6 21.5 4 21 3c-1-.5-3 0-4.5 1.5L13 8 4.8 6.2c-.5-.1-.9.1-1.1.5l-.3.5c-.2.5-.1 1 .3 1.3L9 12l-2 3H4l-1 1 3 2 2 3 1-1v-3l3-2 3.5 5.3c.3.4.8.5 1.3.3l.5-.2c.4-.3.6-.7.5-1.2z',
  minus: 'M5 12h14',
};

export interface MarkProps {
  /** The brand (logos.ts), when it has one. */
  brand?: string;
  /** The account's or payment's kind, for its icon. */
  kind?: string;
  /** Its name: the first letter when there is no brand or icon. */
  name: string;
  /** A subscription's type (streaming, cloud…), for its glyph when it has no brand. */
  type?: string;
  /** An image of one's own not saved yet (a form's): drawn before any kept. */
  img?: string;
  size?: 'xs' | 'sm' | 'lg';
  /** A payee with no brand: its own mark, its initials on a colour its name picks (autoMark). */
  auto?: boolean;
  /** Its category's colour (hues.ts, 1 to 8): an icon or letter is drawn in it, on its soft tint. */
  hue?: number;
  /** An account at a bank, broker or lender: with no logo drawn, its kind in white on a colour its name picks. */
  stock?: boolean;
}

/** How many colours a payee's own mark is drawn in (--auto-0 … in style.css, each 4.5:1 or more with white). */
const autoHues = 8;

/** A payee's own mark: the first letters of its first two words, or one letter for one word, and a colour its name picks, the same each time. */
export function autoMark(name: string): { letters: string; hue: number } {
  const w = cleanPayee(name).replace(/['’]/g, '').split(/[^A-Za-z0-9]+/).filter((x) => x && !/^(the|a|an|of|and)$/i.test(x));
  const letters = (w.length > 1 ? w[0][0] + w[1][0] : (w[0] || name.trim() || '?')[0]).toUpperCase();
  let h = 0;
  for (const c of cleanPayee(name).toLowerCase()) h = (h * 31 + c.charCodeAt(0)) >>> 0;
  return { letters, hue: h % autoHues };
}

const hints: [string, string[]][] = [
  ['spending', ['groceries', 'grocery', 'supermarket']],
  ['insurance', ['insurance', 'insure', 'warranty']],
  ['internet', ['internet', 'wifi', 'wi fi', 'broadband', 'fiber', 'fibre', 'isp']],
  ['phone', ['phone', 'phones', 'mobile', 'cell', 'cellphone', 'wireless']],
  ['water', ['water', 'sewer', 'sewage']],
  ['heat', ['gas', 'propane', 'heating', 'heating oil']],
  ['utilities', ['electric', 'electricity', 'power', 'energy', 'solar']],
  ['trash', ['trash', 'garbage', 'recycling', 'waste']],
  ['home', ['rent', 'hoa', 'mortgage', 'condo', 'property tax', 'lawn', 'pest']],
  ['streaming', ['streaming', 'tv', 'television', 'cable', 'movies', 'movie', 'films', 'cinema', 'theater', 'theatre', 'video']],
  ['music', ['music', 'radio', 'audiobooks', 'audiobook', 'podcasts', 'podcast']],
  ['gaming', ['game', 'games', 'gaming']],
  ['news', ['news', 'newspaper', 'magazine', 'journal', 'times', 'gazette', 'tribune']],
  ['fitness', ['gym', 'fitness', 'yoga', 'pilates', 'workout', 'crossfit', 'climbing']],
  ['cloud', ['cloud', 'storage', 'backup', 'backups', 'hosting', 'server', 'vps', 'domain', 'domains', 'dns', 'vpn', 'seedbox']],
  ['software', ['software', 'app', 'apps', 'license', 'antivirus', 'password manager']],
  ['food', ['meals', 'meal kit', 'meal', 'restaurant', 'coffee', 'lunch', 'snacks']],
  ['health', ['health', 'dental', 'dentist', 'vision', 'medical', 'therapy', 'pharmacy', 'doctor', 'prescription', 'prescriptions']],
  ['school', ['tuition', 'school', 'daycare', 'childcare', 'preschool', 'college', 'lessons']],
];

/** Accounts whose kind says it all: a name never changes their icon. */
const plainKinds = new Set(['checking', 'card', 'investment', 'retirement', 'loan', 'collectible']);

/** The icon a payment's name points to ("Water and sewer" is a drop), or none. */
export function hintOf(kind: string | undefined, name: string | undefined): string | undefined {
  if (!name || (kind && plainKinds.has(kind))) return undefined;
  const w = words(name);
  return hints.find(([, list]) => list.some((h) => w.includes(' ' + h + ' ')))?.[0];
}

/** The household's own images (Plan.Logos), by brand or "name:" and a name: set as the plan is drawn. */
let own: Record<string, string> = {};
/** The keys whose image was picked by hand (Plan.LogosPicked): only those go over a logo drawn for the app. */
let picked = new Set<string>();
export const setOwnLogos = (logos?: Record<string, string>, byHand?: string[]) => { own = logos || {}; picked = new Set(byHand || []); };

/** The household's own image under this key, unless the app draws the brand itself and nobody picked another since. */
export const ownLogo = (key: string, logos: Record<string, string> | undefined, byHand: { has(k: string): boolean }): string | undefined =>
  (settledMark(brands[key]) && !byHand.has(key) ? undefined : logos?.[key]);

/** Where an image of one's own is kept: under its brand, else under its name. */
export const ownKey = (brand: string | undefined, name: string | undefined): string => (brand && brand !== 'none' ? brand : 'name:' + words(name || '').trim());

/** A logo of one's own: a tile or a disc fills its circle; a mark on clear or white is inset, its own margin gone (logoShape.ts). */
function OwnLogo({ cls, src }: { cls: string; src: string }) {
  const [seen, setSeen] = useState<{ src: string; is?: Shape }>({ src, is: knownShape(src) });
  const is = seen.src === src ? seen.is : knownShape(src);
  useEffect(() => {
    if (knownShape(src)) return;
    let live = true;
    shapeOf(src).then((t) => { if (live) setSeen({ src, is: t }); });
    return () => { live = false; };
  }, [src]);
  return <span class={cls + ' logo art own' + (is?.full ? ' full' : '')} style={is?.dark && !is.full ? { backgroundColor: 'var(--logo-dark)' } : undefined} aria-hidden="true">
    <img src={is?.src || src} alt="" style={is?.wide && !is.full ? { width: '82%', height: '82%' } : undefined} /></span>;
}

export function Mark({ brand, kind, name, type, size, img, auto, hue, stock }: MarkProps) {
  const b = brand ? brands[brand] : undefined;
  const cls = 'fmark' + (size ? ' ' + size : '');
  const tint = hue ? ` tint t${hue}` : '';
  // The household's own image for it, before any other; one kept before the app drew the brand gives way to its mark.
  const mine = img ?? ownLogo(ownKey(brand, name), own, picked);
  if (mine) return <OwnLogo cls={cls} src={mine} />;
  if (b?.art) return <span class={cls + ' logo art' + (b.whole ? ' whole' : '')} aria-hidden="true"><img src={'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(b.art)} alt="" /></span>;
  if (b?.letters) return <span class={cls + ' logo mono' + (b.letters.length > 2 ? ' three' : b.letters.length > 1 ? ' two' : '')} style={{ backgroundColor: b.bg, color: b.ink }} aria-hidden="true">{b.letters}</span>;
  if (b) {
    return (
      <span class={cls + ' logo'} style={{ backgroundColor: b.bg, color: b.ink }} aria-hidden="true">
        <svg viewBox="0 0 24 24"><path d={b.path!} fill="currentColor" /></svg>
      </span>
    );
  }
  if (auto && name.trim()) {
    const a = autoMark(name);
    return <span class={cls + ' logo mono auto a' + a.hue + (a.letters.length > 1 ? ' two' : '')} aria-hidden="true">{a.letters}</span>;
  }
  const glyph = (type && type !== 'other' && kindIcons[type] ? type : '') || hintOf(kind, name) || kind;
  const icon = glyph && kindIcons[glyph];
  if (icon && stock && name.trim()) {
    const held = ['checking', 'savings', 'loan'].includes(kind || '') ? 'bank' : kind!;
    return <span class={cls + ' logo auto stock a' + autoMark(name).hue} data-icon={held} aria-hidden="true"><svg viewBox="0 0 24 24"><path d={held === 'bank' ? bankIcon : icon} /></svg></span>;
  }
  if (icon) return <span class={cls + ' icon' + tint} data-icon={glyph} aria-hidden="true"><svg viewBox="0 0 24 24"><path d={icon} /></svg></span>;
  return <span class={cls + ' letter' + tint} aria-hidden="true">{(name || '?').trim().charAt(0).toUpperCase()}</span>;
}

/** A name in words to match: lower case, + as "plus", & as "and", the rest of the punctuation gone. */
const words = (s: string): string => ' ' + s.toLowerCase().replace(/\+/g, ' plus ').replace(/&/g, ' and ').replace(/['’.]/g, '').replace(/[^a-z0-9]+/g, ' ').trim() + ' ';

/** Names people type for a brand that its own name doesn't cover. */
const aliases: Record<string, string> = {
  'maya indie': 'autodeskmaya', 'obsidian sync': 'obsidian', 'adobe photoshop and lightroom': 'adobephotoshop',
  'booking': 'bookingcom', 'hotels': 'hotelscom', 'h and m': 'hm', 'chick fil a': 'chickfila', 'tjs': 'traderjoes', 'trader joes': 'traderjoes',
  'amex': 'americanexpress', 'bofa': 'bankofamerica', 'att': 'atandt', 'hbo': 'max', 'hbo max': 'max', 'prime video': 'amazonprimevideo',
  'prime': 'amazonprime', 'nyt': 'thenewyorktimes', 'ny times': 'thenewyorktimes', 'new york times': 'thenewyorktimes', 'openai': 'chatgpt',
  'anthropic': 'claude', 'game pass': 'xboxgamepass', 'xbox': 'xboxgamepass', 'psn': 'playstation', 'ps plus': 'playstation',
  'comcast': 'xfinity', 'youtube premium': 'youtube', 'amc theatres': 'amc', 'a list': 'amc',
  'fid bkg': 'fidelity', 'fidelity investments': 'fidelity', 'florida power': 'fpl', 'florida power and light': 'fpl', 'applecard': 'apple', 'gs bank': 'goldmansachs', 'gsbank': 'goldmansachs', 'royal caribbean international': 'royalcaribbean',
  'plex pass': 'plex', 'mullvad': 'mullvad', 'aws': 'aws', 'digital ocean': 'digitalocean', 'nitro': 'discord', 'docker hub': 'docker',
  // Subscriptions and shops, as people and statements write them.
  'yt music': 'youtubemusic', 'espn': 'espnplus', 'discovery plus': 'discoveryplus', 'mgm plus': 'mgmplus', 'amc plus': 'amcplus', 'apple fitness': 'applefitness', 'apple news': 'applenews', 'iheartradio': 'iheart', 'scribd': 'everand',
  'wsj': 'wallstreetjournal', 'economist': 'economist', 'washington post': 'thewashingtonpost', 'monarch': 'monarch', 'real debrid': 'realdebrid', 'nvidia': 'geforcenow', 'nest aware': 'googlehome', 'orange theory': 'orangetheory', 'ww': 'weightwatchers', 'weight watchers': 'weightwatchers', 'kindle unlimited': 'kindle',
  'heb': 'heb', 'winn dixie': 'winndixie', 'stop shop': 'stopandshop', 'dollar shave': 'dollarshaveclub', 'dennys': 'dennys', 'popeye': 'popeyes', 'tj maxx': 'tjmaxx', 'ann taylor': 'anntaylor', 'loft outlet': 'anntaylor', 'comenity': 'comenity', 'jared the': 'jared', 'coach com': 'coach', 'saks': 'saks', 'raymour': 'raymour', 'harley': 'harleydavidson', 'tjmaxx': 'tjmaxx', 'ulta': 'ulta', 'dicks': 'dickssportinggoods', 'vs pink': 'victoriassecret', 'jc penney': 'jcpenney',
  'rcl': 'royalcaribbean', 'rccl': 'royalcaribbean', 'royal carib': 'royalcaribbean', 'ncl': 'norwegiancruise', 'coke': 'cocacola', 'us postal service': 'usps', 'crunch gym': 'crunch', 'home depot': 'thehomedepot', 'sams': 'samsclub',
  // A bank as its card or statement names it.
  'tsp': 'thriftsavingsplan', 'jpmorgan': 'jpmorgan', 'jpmorgan chase': 'chase', 'health equity': 'healthequity', 'capital group': 'americanfunds', 'tasty trade': 'tastytrade', 'm1': 'm1finance',
  'loan depot': 'loandepot', 'penny mac': 'pennymac', 'etrade': 'etrade', 'ibkr': 'interactivebrokers', 't rowe': 'troweprice', 'm and t': 'mtbank', 'cap one': 'capitalone', 'pentagon federal': 'penfed',
  'principal 401k': 'principal', 'principal 401 k': 'principal', 'first national bank of omaha': 'firstnational', 'optum hsa': 'optumbank', 'lightstream': 'lightstream', 'sallie mae': 'salliemae',
  // A card by its own name, as its issuer lists it.
  'americanexpress': 'americanexpress', 'blue cash': 'americanexpress', 'blue business': 'americanexpress', 'everyday preferred': 'americanexpress',
  'sapphire preferred': 'chase', 'sapphire reserve': 'chase', 'freedom unlimited': 'chase', 'freedom flex': 'chase', 'quicksilver': 'capitalone', 'venture x': 'capitalone', 'savorone': 'capitalone',
  'double cash': 'citi', 'custom cash': 'citi',
  // Payees as people and statements shorten them.
  'container store': 'containerstore', 'butcher box': 'butcherbox', 'abercrombie': 'abercrombie', 'cold stone': 'coldstone', 'tropical smoothie': 'tropicalsmoothie', 'f45': 'f45', 'winco': 'winco', 'lime': 'limescooter',
  'banfield pet': 'banfield', 'autocad lt': 'autocad', 'photoshop': 'adobephotoshop', 'lightroom': 'adobelightroom', 'illustrator': 'adobeillustrator', 'premiere pro': 'adobepremiere', 'indesign': 'adobeindesign', 'after effects': 'adobeaftereffects', 'solidworks for makers': 'solidworks', 'twitter': 'xcorp', 'x premium': 'xcorp', 'ms word': 'microsoftword', 'ms excel': 'microsoftexcel', 'microsoft office': 'microsoft365', 'office 365': 'microsoft365', 'ms office': 'microsoft365', 'ollies': 'ollies', 'fridays': 'tgifridays',
  'aaa': 'aaaclub', 'alamo': 'alamorent', 'national car': 'nationalcar', 'thrifty': 'thriftycar', 'dollar rent': 'dollarcar', 'lime ride': 'limescooter', 'vca': 'vcahospitals', 'moes': 'moessouthwest', 'cava': 'cavagrill', 'kfc': 'kfc',
  'latam': 'latamairlines', 'avelo': 'aveloair', 'loves': 'lovestravel', 'life time': 'lifetimefitness', 'teco': 'tecoenergy', 'socaledison': 'southerncaledison', 'sce': 'southerncaledison', 'cricket': 'cricketwireless', 'hartford': 'thehartford',
  'dave and busters': 'davebusters', 'd and b': 'davebusters', 'fresh market': 'thefreshmarket', 'tiffany': 'tiffany', 'wm': 'wastemanagement', 'h and r block': 'hrblock', 'st judes': 'stjude', 'north face': 'northface', 'truly nolen pest': 'trulynolen', 'monday com': 'mondaycom',
  'citibank': 'citi', 'schwab': 'schwab', 'marcus by goldman sachs': 'marcus', 'apple wallet': 'apple', 'apple cash': 'apple',
};

/** Each brand's names in words, longest first, so "Amazon Prime Video" wins over "Amazon". */
let named: [string, string][] | undefined;
const brandWords = (): [string, string][] => named ??= [
  ...Object.keys(brands).map((k): [string, string] => [words(brands[k].name), k]),
  ...Object.entries(aliases).map(([a, k]): [string, string] => [words(a), k]),
].filter(([, k]) => brands[k]).sort((a, b) => b[0].length - a[0].length);

const loose = new Set(['box', 'hey', 'public', 'calm', 'square', 'medium', 'delta', 'shell', 'ea', 'zoom', 'steam', 'notion', 'regal', 'frontier', 'travelers',
  'nationwide', 'gemini', 'kraken', 'regions', 'optimum', 'marcus', 'empower', 'acorns', 'affirm', 'philo', 'cox', 'bp', 'wix', 'starz', 'ring', 'max',
  'gap', 'subway', 'bookingcom', 'hotelscom', 'ross', 'giant', 'michaels', 'staples', 'enterprise', 'disney', 'carnival', 'factor', 'cursor', 'brilliant', 'nebula', 'dropout',
  'oura', 'obsidian', 'whoop', 'equinox', 'shudder', 'monarch', 'sprouts', 'speedway', 'bloomberg', 'burlington', 'marshalls', 'puma', 'viki', 'dell', 'hp', 'ups', 'rei', 'arlo', 'perplexity', 'ancestry',
  'harperwriting', 'buzztranscribe', 'blender', 'bruno', 'postman', 'loom', 'audacity', 'darktable', 'ardour', 'truevalue', 'banfield', 'aaaclub', 'alamorent', 'thriftycar', 'cavagrill', 'latamairlines', 'aveloair', 'lovestravel', 'lifetimefitness', 'cricketwireless', 'thehartford', 'tiffany', 'meta', 'threads', 'tinder', 'vans', 'norton', 'bumble', 'patagoniaclothing', 'kayak', 'emirates',
  'hollister', 'skims', 'telegram', 'gog', 'goodyear', 'homey', 'ralphs', 'miro', 'pilotflyingj', 'southerncaledison', 'wastemanagement', 'kobo', 'conoco', 'remitly', 'moessouthwest', 'vcahospitals', 'ipsy', 'tecoenergy',
  'limescooter', 'mobil', 'espnplus', 'samsclub', 'weightwatchers', 'economist', 'papertrail', 'dickssportinggoods']);
const tails = new Set(['subscription', 'membership', 'plan', 'plus', 'premium', 'pro', 'insurance', 'bank', 'bill', 'account', 'card', 'monthly', 'yearly', 'annual', 'one', 'credit', 'checking', 'savings', 'protect', 'core', 'paid', 'standard', 'basic']);
const alone = (w: string, n: string): boolean => w.startsWith(n) && w.slice(n.length).trim().split(' ').filter(Boolean).every((t) => tails.has(t));

/** A car's model, as people type it, to its make: only a car's name is read for these ("Mazda 3", "CX-5", "F-150"). */
const models: Record<string, string> = Object.fromEntries(Object.entries({
  mazda: 'mazda3|mazda 3|mazda6|cx 3|cx 30|cx 5|cx 50|cx 70|cx 9|cx 90|mx 5|miata',
  ford: 'f 150|f150|f 250|mustang|explorer|escape|bronco|ranger|maverick|edge|expedition|mach e',
  toyota: 'rav4|rav 4|camry|corolla|tacoma|tundra|highlander|prius|4runner|sienna|sequoia|venza|crown',
  honda: 'civic|accord|cr v|crv|hr v|pilot|odyssey|passport|ridgeline',
  tesla: 'model 3|model y|model s|model x|cybertruck',
  subaru: 'outback|forester|crosstrek|impreza|ascent|wrx|legacy',
  hyundai: 'elantra|sonata|tucson|santa fe|palisade|kona|ioniq 5|ioniq 6',
  kia: 'telluride|sorento|sportage|soul|forte|ev6|ev9|carnival|niro',
  nissan: 'altima|rogue|sentra|pathfinder|leaf|frontier|murano|kicks|versa',
  chevrolet: 'silverado|equinox|malibu|tahoe|suburban|bolt|corvette|colorado|traverse|blazer|trax|chevy',
  jeep: 'wrangler|cherokee|grand cherokee|gladiator|compass|renegade',
  volkswagen: 'jetta|golf|tiguan|atlas|passat|id 4|vw',
  volvo: 'xc40|xc60|xc90|v60|s60',
  bmw: '3 series|5 series|x1|x3|x5|x7|i4|ix',
  audi: 'a3|a4|a6|q3|q5|q7|e tron',
}).flatMap(([make, list]) => list.split('|').map((m) => [m, make])));

/** The brands found so far, by name and kind: the same few shops are asked about once for every transaction. */
const brandsFound = new Map<string, string | undefined>();
export function brandOf(institution: string | undefined, name: string | undefined, kind?: string): string | undefined {
  if (institution) return institution;
  const key = (kind || '') + '|' + (name || '');
  if (brandsFound.has(key)) return brandsFound.get(key);
  if (brandsFound.size >= 2000) brandsFound.clear();
  const b = findBrand(name, kind);
  brandsFound.set(key, b);
  return b;
}

function findBrand(name: string | undefined, kind?: string): string | undefined {
  // Something else and collectibles pick no brand (a ring is no doorbell).
  if (kind === 'other' || kind === 'collectible') return undefined;
  const w = words(name || '');
  const b = brandWords().find(([n, k]) => w.includes(n) && (!loose.has(k) || alone(w, n)))?.[1];
  // "Platinum Card" and "Gold Card" alone are American Express's; with an issuer's name, that issuer's (above).
  if (!b && kind === 'card' && /^ ?(the )?(platinum|gold|green) card ?$/.test(w)) return 'americanexpress';
  if (b || kind !== 'car') return b;
  const m = Object.keys(models).filter((k) => w.includes(' ' + k + ' ')).sort((a, b) => b.length - a.length)[0];
  return m && brands[models[m]] ? models[m] : undefined;
}

export const payeeBrand = (institution: string | undefined, payee: string | undefined): string | undefined =>
  // "Walmart+" as typed is not Walmart: cleaning a payee drops the plus.
  institution === 'none' ? undefined : (!institution && /\w\+/.test(payee || '') && brandOf(undefined, payee)) || brandOf(institution, cleanPayee(payee)) || brandOf(undefined, payee);

/** Whether a payee is a planned payment's: alike its name, or of its brand ("NETFLIX.COM" and Netflix). */
export const paysAlike = (payee: string, x: finance.Payment): boolean => {
  const b = payeeBrand(undefined, payee);
  return alike(payee, x.name) || (!!b && b === brandOf(x.institution, x.name, x.kind));
};

/** A bank's building. */
const bankIcon = 'M3 9l9-5 9 5M5 9v9M10 9v9M14 9v9M19 9v9M3 20h18';

/** Accounts a bank, broker or lender holds: one no logo is drawn for still gets a mark of its own, its kind in white on a colour from its name. */
const heldBy = new Set(['checking', 'savings', 'card', 'investment', 'retirement', 'loan']);

/** An account's mark: its brand (picked, or in its name, or its car's model), else its kind's icon. */
export function AcctMark({ a, size }: { a: finance.Account; size?: 'sm' | 'lg' }) {
  return <Mark brand={brandOf(a.institution, a.name, a.kind)} kind={a.kind} name={a.name} size={size} stock={heldBy.has(a.kind)} />;
}

/** A person's initial in their colour (person-0 … person-3 in style.css); two overlap. */
export function Who({ name, n, size }: { name: string; n: number; size?: 'sm' | 'lg' }) {
  return <span class={`fwho p${n}` + (size ? ' ' + size : '')} aria-hidden="true">{(name || '?').charAt(0).toUpperCase()}</span>;
}

/** Stores and others whose own card is one people carry: listed for a card, after the banks (the owner, Dec 23). */
const storeCards = `amazon americaneagle apple athleta autozone bananarepublic bathandbodyworks bestbuy belk bloomingdales brooksbrothers cabelas costco delta dickssportinggoods dillards
  disney gap guitarcenter harleydavidson hilton homegoods ikea jcpenney jcrew kohls lowes macys marriott marshalls menards neimanmarcus nordstrom oldnavy paypal petco petsmart
  samsclub sears sephora shell target sweetwater thehomedepot tjmaxx tractorsupply ulta unitedairlines venmo victoriassecret walmart wayfair williamssonoma`.split(/\s+/);

/** What a logo's picker offers for this kind; search looks past it, at every brand (a store's card, a carmaker's loan). */
export function brandsFor(kind: string): string[] {
  const want = { checking: ['bank'], savings: ['bank'], card: ['card', 'bank'], investment: ['investment'], retirement: ['investment'], loan: ['bank'], car: ['car'], home: ['home'] }[kind];
  const byName = (list: string[]) => list.sort((a, b) => brands[a].name.localeCompare(brands[b].name));
  const fits = byName(Object.keys(brands).filter((k) => (want ? want.includes(brands[k].kind) : !brands[k].kind || brands[k].kind === 'card')));
  if (!want || kind === 'car' || kind === 'home') return fits;
  const makes = kind === 'loan' ? byName(Object.keys(brands).filter((k) => brands[k].kind === 'car')) : [];
  const stores = kind === 'card' ? byName(storeCards.filter((k) => brands[k] && !fits.includes(k))) : [];
  return [...fits, ...stores, ...makes, ...byName(Object.keys(brands).filter((k) => ['bank', 'investment', 'card'].includes(brands[k].kind) && !fits.includes(k)))];
}

/** Every brand, for a payment's picker: bills first, then the rest. */
export const allBrands = (): string[] => Object.keys(brands).sort((a, b) => (brands[a].kind ? 1 : 0) - (brands[b].kind ? 1 : 0) || brands[a].name.localeCompare(brands[b].name));

const bare = (s: string) => s.normalize('NFD').toLowerCase().replace(/[^a-z0-9]/g, '');

/** One letter wrong, missing or too many between them, at most. */
function near(a: string, b: string): boolean {
  if (Math.abs(a.length - b.length) > 1) return false;
  let i = 0, j = a.length, k = b.length;
  while (i < j && i < k && a[i] === b[i]) i++;
  while (j > i && k > i && a[j - 1] === b[k - 1]) { j--; k--; }
  return j - i <= 1 && k - i <= 1;
}

/** The brands a search finds: those listed first, then every other. Spaces and marks don't count ("BestBuy", "jcpenney"), another name
 *  for it does ("BofA"), and with none found, one letter may be off ("JC Penny"). */
export function searchBrands(q: string, listed: string[]): string[] {
  const want = bare(q);
  if (!want) return listed;
  const have = new Set(listed), all = [...listed, ...allBrands().filter((k) => !have.has(k))];
  const known = findBrand(q);
  const found = all.filter((k) => k === known || bare(brandName(k)).includes(want));
  // What starts with it goes first: "gap" is Gap before Singapore Airlines.
  const starts = (k: string) => (k === known || bare(brandName(k)).startsWith(want) ? 0 : 1);
  if (found.length || want.length < 5) return found.sort((a, b) => starts(a) - starts(b));
  return all.filter((k) => { const n = bare(brandName(k)); return [-1, 0, 1].some((d) => near(want, n.slice(0, want.length + d))); });
}

export const brandName = (k: string): string => brands[k]?.name || k;

/** What a subscription can be for, in the order the form lists them. */
export const subTypes: [string, string][] = [['streaming', 'Streaming and music'], ['software', 'Software and apps'], ['cloud', 'Cloud and homelab'], ['gaming', 'Gaming'], ['news', 'News and reading'], ['fitness', 'Fitness'], ['food', 'Food and delivery'], ['phone', 'Phone'], ['other', 'Other']];
export const subTypeName = (t: string): string => subTypes.find(([k]) => k === t)?.[1] || t.charAt(0).toUpperCase() + t.slice(1);

/** The type each brand's subscription mostly is. */
const brandTypes: Record<string, string> = Object.fromEntries(Object.entries({
  streaming: 'youtubetv youtubemusic espnplus discoveryplus mgmplus amcplus britbox shudder criterion mubi curiositystream nebula dropout viki hidive soundcloud qobuz iheart everand siriusxm showtime starz tubi hbo netflix spotify youtube max paramountplus disneyplus hulu peacock amazonprimevideo appletv applemusic crunchyroll fubotv tidal pandora deezer amazonmusic audible plex twitch amc',
  software: 'perplexity cursor midjourney figma obsidian notion lastpass dashlane masterclass babbel rosettastone brilliant monarch microsoft365 1password bitwarden chatgpt claude duolingo ynab github docker proton',
  cloud: 'icloud googleone dropbox backblaze tailscale cloudflare hetzner digitalocean aws namecheap porkbun mullvad nordvpn synology ring',
  gaming: 'geforcenow applearcade xboxgamepass playstation nintendoswitch discord',
  news: 'thenewyorktimes wallstreetjournal thewashingtonpost theathletic economist bloomberg theatlantic applenews medium substack patreon',
  fitness: 'peloton strava applefitness weightwatchers noom myfitnesspal alltrails oura whoop lafitness anytimefitness equinox crunch orangetheory planetfitness',
  food: 'hellofresh factor blueapron homechef doordash ubereats uber',
  phone: 'verizon tmobile atandt visiblebyverizon mintmobile googlefi usmobile boostmobile',
}).flatMap(([type, list]) => list.split(' ').map((b) => [b, type])));

/** The type a subscription is suggested as: from its brand, else a word in its name; none when neither says. */
export function suggestType(institution: string | undefined, name: string | undefined): string {
  const b = brandOf(institution, name);
  if (b && brandTypes[b]) return brandTypes[b];
  const h = hintOf('subscriptions', name);
  return h === 'music' ? 'streaming' : h && subTypes.some(([k]) => k === h) ? h : '';
}

/** A subscription's type: the one picked, else the one suggested, else other. */
export const typeOf = (x: finance.Payment): string => x.type || suggestType(x.institution, x.name) || 'other';

/** A payment's mark: its brand (picked, or in its name), else its type's or name's glyph, else its kind's icon. */
export function PayMark({ x, size }: { x?: finance.Payment; size?: 'sm' | 'lg' }) {
  return <Mark brand={brandOf(x?.institution, x?.name)} kind={x?.kind} name={x?.name || '?'} type={x?.kind === 'subscriptions' ? x?.type : undefined} size={size} hue={x ? kindHueOf(x.kind) : undefined} />;
}

/** The category a payment to a brand mostly is, beyond its subscription type: bills, shops, lenders. */
const brandKinds: Record<string, string> = Object.fromEntries(Object.entries({
  utilities: 'spectrum xfinity cox optimum googlefiber starlink frontier centurylink dukeenergy pge coned',
  spending: 'costco walmart target amazon kohls kroger walgreens cvs lowes thehomedepot bestbuy macys etsy ebay starbucks mcdonalds chipotle shell chevron exxon bp instacart',
  car: 'geico progressive',
  home: 'rocketmortgage mrcooper zillow',
  loans: 'nelnet mohela sofi',
}).flatMap(([kind, list]) => list.split(' ').map((b) => [b, kind])));

/** The category a new payment to a brand is suggested as (Netflix a subscription, Verizon a utility, Toyota the car); none when the brand does not say. */
export function kindForBrand(brand: string | undefined): string | undefined {
  if (!brand || !brands[brand]) return undefined;
  if (brandKinds[brand]) return brandKinds[brand];
  const k = brands[brand].kind;
  if (k === 'car' || k === 'home') return k;
  if (k === 'card') return 'cards';
  const t = brandTypes[brand];
  return t === 'phone' ? 'utilities' : t ? 'subscriptions' : undefined;
}
