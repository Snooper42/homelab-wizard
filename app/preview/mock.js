// Status shows every app in the previews and tests unless a shot asks
// for the folded view (statusOpen: '').
try { localStorage.setItem('homelab.statusOpen', (window.__MOCK || {}).statusOpen ?? 'all'); } catch { /* none */ }
// Tidy Up's tab kept from an earlier run, when a test gives one.
try { if ((window.__MOCK || {}).tidyTab) localStorage.setItem('homelab.tidyTab', window.__MOCK.tidyTab); } catch { /* none */ }
// A stand-in for the Go backend, so the frontend can run in a plain browser
// for screenshots and quick checks. shoot.mjs fills window.__MOCK with the
// real catalog (from `homelab apps --json`) and example state; every method
// app.go binds is answered here from that data.
(() => {
  const M = window.__MOCK;
  // Settings › Alerts as it starts: every kind told of, two devices, the one asking first on the web page.
  const alertView = () => (M.alertSettings ??= {
    kinds: [['down', 'Something stops', 'An app, a public address or a check fails.', 1, 0], ['back', 'Back to normal', 'What had stopped works again.', 0, 1], ['updates', 'Updates', 'What the nightly updates did, and one undone.', 0, 1],
      ['backups', 'Backups', 'A backup that failed, and the monthly reminders.', 1, 1], ['drives', 'Drives and memory', 'A drive filling up, or memory nearly full.', 0, 1], ['library', 'Library', 'Broken links, and downloads that need a look.', 0, 1],
      ['ready', 'Ready to watch', 'Something you asked for has arrived.', 0, 1], ['finances', 'Finances', 'Bills due, paydays, and a bank to sign in to.', 0, 0], ['weekly', 'Weekly summary', 'The homelab\'s week, on Sundays.', 0, 0]]
      .map(([id, name, says, serious, canWait]) => ({ id, name, says, serious: !!serious, canWait: !!canWait, choice: {} })),
    screen: true, screenSound: false, quiet: '22-7', summaryHour: 18, mayChange: !document.documentElement.classList.contains('companion') || document.documentElement.classList.contains('can-change'),
    devices: [...(document.documentElement.classList.contains('companion') ? [{ id: 'me', name: 'My iPhone', on: true, me: true }] : []), { id: 'ipad', name: 'Kitchen iPad', on: true }],
  });
  // Made-up albums (and films, books…) for a library's page, and their covers (the Mac serves real ones at /covers/…).
  const tidyAlbums = [['OK Computer', 'Radiohead', '1997', 12, 12], ['Blue', 'Joni Mitchell', '1971', 10, 10], ['Rumours', 'Fleetwood Mac', '1977', 11, 0], ['Illmatic', 'Nas', '1994', 10, 10], ['Kind of Blue', 'Miles Davis', '1959', 5, 0], ['Discovery', 'Daft Punk', '2001', 14, 14], ['Abbey Road', 'The Beatles', '1969', 17, 17], ['Ctrl', 'SZA', '2017', 14, 6], ['In Rainbows', 'Radiohead', '2007', 10, 10], ['Lemonade', 'Beyoncé', '2016', 12, 12], ['Grace', 'Jeff Buckley', '1994', 10, 10], ['Hounds of Love', 'Kate Bush', '1985', 12, 0], ['Remain in Light', 'Talking Heads', '1980', 8, 8], ['Blonde', 'Frank Ocean', '2016', 17, 17], ['Horses', 'Patti Smith', '1975', 8, 8], ['Pet Sounds', 'The Beach Boys', '1966', 13, 13]];
  const tidyMadeUp = (kind, n) => Array.from({ length: n }, (_, i) => {
    const [t, artist, year, tracks, lyrics] = tidyAlbums[i % tidyAlbums.length];
    const title = i < tidyAlbums.length ? t : `${t} (Deluxe ${Math.floor(i / tidyAlbums.length) + 1})`;
    return { id: `${artist}/${title} (${year})`, title, sub: `${artist} · ${year}`, artist, year, tracks, lyrics, lyricsKnown: i % 10 !== 9, size: tracks * 31e6 + i * 1e6, added: Math.floor(Date.now() / 1000) - i * 3600, cover: i % 9 !== 8 };
  });
  // Films and shows (Movies' and TV's tables): their year or seasons and episodes, size, and the engine's word on them.
  const tidyFilms = [['Heat', '1995', 42.1e9, 'shrinking'], ['Dune: Part Two', '2024', 18.4e9, 'could'], ['Arrival', '2016', 9.2e9, ''], ['Blade Runner 2049', '2017', 31.7e9, 'could'], ['Spirited Away', '2001', 6.8e9, ''], ['The Thing', '1982', 24e9, 'shrinking'], ['Paddington 2', '2017', 7.1e9, ''], ['Parasite', '2019', 8.9e9, ''], ['Mad Max: Fury Road', '2015', 27.5e9, 'could'], ['Past Lives', '2023', 5.4e9, ''], ['Ronin', '1998', 12.2e9, ''], ['Alien', '1979', 22.8e9, 'could']];
  const tidyShows = [['Severance', 2, 19, 61e9, 'shrinking'], ['The Bear', 3, 28, 44e9, ''], ['Slow Horses', 4, 24, 52e9, ''], ['Bluey', 3, 151, 38e9, ''], ['The Wire', 5, 60, 210e9, 'could'], ['Andor', 2, 24, 96e9, 'could'], ['Shōgun', 1, 10, 31e9, ''], ['Taskmaster', 17, 170, 88e9, '']];
  const tidyBookList = [['Project Hail Mary', 'Andy Weir', 'EPUB', 4.1e6], ['Piranesi', 'Susanna Clarke', 'EPUB', 1.2e6], ['Leviathan Wakes', 'James S. A. Corey', 'EPUB, PDF', 9.8e6], ['The Fifth Season', 'N. K. Jemisin', 'EPUB', 2.3e6], ['Circe', 'Madeline Miller', 'EPUB', 3e6], ['A Memory Called Empire', 'Arkady Martine', 'EPUB', 2.7e6], ['Children of Time', 'Adrian Tchaikovsky', 'MOBI', 3.6e6], ['Station Eleven', 'Emily St. John Mandel', 'EPUB', 2.1e6]];
  const tidyBooks = (n) => Array.from({ length: n }, (_, i) => {
    const [t, author, formats, size] = tidyBookList[i % tidyBookList.length], title = i < tidyBookList.length ? t : `${t} ${Math.floor(i / tidyBookList.length) + 1}`;
    return { id: `${author}/${title} (${i + 1})`, title, sub: author, artist: author, formats, size, added: Math.floor(Date.now() / 1000) - i * 3600, cover: i % 5 !== 4 };
  });
  // Audiobooks (Author/Book) and comics' series (with their issues), for their tables.
  const tidyListens = [['Project Hail Mary', 'Andy Weir', 1.1e9], ['The Hobbit', 'J. R. R. Tolkien', 0.62e9], ['Leviathan Wakes', 'James S. A. Corey', 0.98e9], ['Educated', 'Tara Westover', 0.71e9], ['Dune', 'Frank Herbert', 1.4e9], ['Piranesi', 'Susanna Clarke', 0.43e9], ['The Martian', 'Andy Weir', 0.66e9], ['Born a Crime', 'Trevor Noah', 0.51e9]];
  const tidyAudiobooks = (n) => Array.from({ length: n }, (_, i) => {
    const [t, author, size] = tidyListens[i % tidyListens.length], title = i < tidyListens.length ? t : `${t} ${Math.floor(i / tidyListens.length) + 1}`;
    return { id: `${author}/${title}`, title, sub: author, artist: author, size: size + i * 1e6, added: Math.floor(Date.now() / 1000) - i * 3600, cover: i % 6 !== 5 };
  });
  const tidySeries = [['Saga', 66, 3.9e9], ['Monstress', 50, 2.6e9], ['Paper Girls', 30, 1.4e9], ['Sandman', 75, 4.2e9], ['One Piece', 105, 9.8e9], ['Lumberjanes', 75, 3.1e9], ['Berserk', 41, 5.5e9], ['Ms. Marvel', 38, 1.7e9]];
  const tidyComics = (n) => Array.from({ length: n }, (_, i) => {
    const [t, issues, size] = tidySeries[i % tidySeries.length], title = i < tidySeries.length ? t : `${t} (${2000 + i})`;
    return { id: title, title, sub: `${issues} issues`, issues, size, added: Math.floor(Date.now() / 1000) - i * 3600, cover: i % 5 !== 4 };
  });
  // Games (roms/{platform}/{game}): each with its platform's folder as its sub, as RomM keeps them.
  const tidyRoms = [['Super Mario World', 'snes'], ['Wii Sports', 'wii'], ['Final Fantasy VII', 'psx'], ['Pokémon Emerald', 'gba'], ['The Legend of Zelda: Ocarina of Time', 'n64'], ['Sonic the Hedgehog 2', 'genesis'], ['Metroid Prime', 'gc'], ['Tetris', 'gb'], ['Shenmue', 'dc'], ['Mario Kart DS', 'nds'], ['Metal Slug', 'arcade'], ['Super Smash Bros. Brawl', 'wii']];
  const tidyGames = (n) => Array.from({ length: n }, (_, i) => {
    const [t, platform] = tidyRoms[i % tidyRoms.length], title = i < tidyRoms.length ? t : `${t} ${Math.floor(i / tidyRoms.length) + 1}`;
    return { id: `${platform}/${title}.zip`, title, sub: platform, added: Math.floor(Date.now() / 1000) - i * 3600 };
  });
  const tidyVideos = (kind, n) => Array.from({ length: n }, (_, i) => {
    const added = Math.floor(Date.now() / 1000) - i * 3600;
    if (kind === 'tv') {
      const [title, seasons, episodes, size, shrink] = tidyShows[i % tidyShows.length], t = i < tidyShows.length ? title : `${title} ${Math.floor(i / tidyShows.length) + 1}`;
      return { id: t, title: t, sub: `${seasons} season${seasons === 1 ? '' : 's'}`, seasons, episodes, size, shrink, added, cover: true };
    }
    const [title, year, size, shrink] = tidyFilms[i % tidyFilms.length], t = i < tidyFilms.length ? title : `${title} ${Math.floor(i / tidyFilms.length) + 1}`;
    return { id: `${t} (${year})`, title: t, sub: year, year, size, shrink, added, cover: i % 7 !== 6, unwatched: i % 3 === 1, quality: ['1080p', '4K', '1080p', '720p', '1080p', '4K', 'SD', '1080p'][i % 8], ...(i === 5 ? { quality: '', unreadable: true } : {}) };
  });
  // Podcasts (a folder each, Audiobookshelf's): episodes, size, and when the newest came (added).
  const tidyShowsHeard = [['The Daily', 412, 9.8e9, 0.4], ['Hardcore History', 71, 14.2e9, 41], ['Radiolab', 238, 6.1e9, 3], ['99% Invisible', 560, 11.7e9, 2], ['Serial', 54, 1.9e9, 210], ['Reply All', 190, 4.4e9, 900], ['Song Exploder', 260, 2.6e9, 6], ['This American Life', 120, 5.3e9, 5]];
  const tidyPodcasts = (n) => Array.from({ length: n }, (_, i) => {
    const [t, episodes, size, days] = tidyShowsHeard[i % tidyShowsHeard.length], title = i < tidyShowsHeard.length ? t : `${t} ${Math.floor(i / tidyShowsHeard.length) + 1}`;
    return { id: title, title, sub: `${episodes} episodes`, episodes, size, added: Math.floor(Date.now() / 1000 - (days + Math.floor(i / tidyShowsHeard.length) * 30) * 86400), cover: i % 7 !== 6 };
  });
  window.__tidyCover = (kind, id) => {
    const c = ([...id].reduce((t, ch) => t + ch.charCodeAt(0), 0) * 47) % 360;
    return 'data:image/svg+xml,' + encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" width="60" height="60"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="hsl(${c},45%,55%)"/><stop offset="1" stop-color="hsl(${c + 30},45%,32%)"/></linearGradient></defs><rect width="100%" height="100%" fill="url(#g)"/></svg>`);
  };
  // The platform the page believes it runs on (os-mac and ⌘ shortcuts, or not).
  if (M.platform) Object.defineProperty(Navigator.prototype, 'platform', { get: () => M.platform });
  const listeners = {};
  const bankState = () => { const M = window.__MOCK, banks = M.plaidBanks || []; return { on: !!M.bankOn || !!banks.length, simplefin: !!M.bankOn, refused: !!M.bankOn && !!M.bankRefused, plaid: !!M.plaidKeys, left: 10 - banks.length, banks }; };
  const later = (v, ms = 40) => new Promise((r) => setTimeout(() => r(structuredClone(v)), ms));
  const copyAsked = (what, next) => later(null).then(() => { (M.copyAsked ||= []).push(what.join(' ')); if (M.copyFails) throw new Error(M.copyFails); M.secondCopy = { ...M.secondCopy, ...next() }; });
  const wizardIn = () => { sessionStorage.setItem('mock.wizard', M.wizard.version); M.host = { ...M.host, version: M.wizard.version }; M.wizardGoing = false; };
  if (sessionStorage.getItem('mock.wizard')) M.host = { ...M.host, version: sessionStorage.getItem('mock.wizard') };
  const emit = (name, data) => (listeners[name] || []).forEach((fn) => fn(data));
  const updateState = () => ({ state: '', notes: [], files: 0, app: false, downloaded: false, installOnQuit: M.installOnQuit ?? true, canInstallOnQuit: true,
    looked: new Date(Date.now() - 3 * 60e3).toISOString(), ...(M.update || {}) });
  // Investments read again after a buy or a sale is changed or deleted: the holding's shares and paid from what is left of
  // its trades (gone with none left), its worth at the price it had; the account's balance its holdings and its cash.
  const mockTradesRead = (account, symbol) => {
    const left = (M.investTrades || []).filter((t) => t.account === account && t.symbol === symbol);
    const accounts = M.finances.plan.accounts.map((a) => {
      if (a.id !== account) return a;
      const cash = a.balance - (a.holdings || []).reduce((t, h) => t + h.value, 0);
      const holdings = (a.holdings || []).flatMap((h) => {
        if (h.symbol !== symbol) return [h];
        const shares = left.reduce((t, x) => t + (x.sold ? -x.shares : x.shares), 0);
        const paid = left.reduce((t, x) => t + (x.sold ? -x.total : x.total), 0);
        return shares > 0 ? [{ ...h, shares, paid: Math.round(paid * 100) / 100, value: Math.round((h.value / h.shares) * shares * 100) / 100 }] : [];
      });
      return { ...a, holdings, balance: Math.round((cash + holdings.reduce((t, h) => t + h.value, 0)) * 100) / 100 };
    });
    M.finances = { ...M.finances, plan: { ...M.finances.plan, accounts, holdingsRead: new Date().toISOString() } };
    const held = accounts.filter((a) => a.holdings?.length);
    return { view: M.finances, unmatched: [], accounts: held.length, holdings: held.reduce((t, a) => t + a.holdings.length, 0) };
  };
  // Lets a smoke test stand in for the Mac menu's events.
  window.__emit = emit;

  window.runtime = {
    EventsOn(name, fn) {
      (listeners[name] ??= []).push(fn);
      return () => { listeners[name] = listeners[name].filter((f) => f !== fn); };
    },
    EventsEmit: emit,
    ClipboardSetText: (v) => { M.clipboard = v; return Promise.resolve(true); },
    ClipboardGetText: () => Promise.resolve(M.clipboard || ''),
  };

  // A stand-in for the QR code the Go side draws: a checkerboard of the same size.
  const qrStandIn = 'data:image/svg+xml,' + encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 33 33" shape-rendering="crispEdges"><rect width="33" height="33" fill="#fff"/><path d="' +
    Array.from({ length: 25 * 25 }, (_, i) => ((i * 7919) % 3 === 0 ? `M${4 + (i % 25)} ${4 + Math.floor(i / 25)}h1v1h-1z` : '')).join('') + '"/></svg>');
  const appByID = (id) => M.catalog.apps.find((a) => a.id === id) || { id, name: id };

  window.go = { main: { App: {
    Host: () => later(M.host),
    // Measure now: the disks measured again (M.measured, else as they were), counted for the smokes.
    MeasureStorage: () => { M.measuredCount = (M.measuredCount || 0) + 1; if (M.measured) M.host = { ...M.host, disks: M.measured }; return later(M.host.disks); },
    // health: how this machine looks after the homelab (Setup's tiles, Status' line).
    // M.healthFails: Setup's facts not read (the agent not answering yet), so Home draws This machine.
    Health: () => (M.healthFails ? Promise.reject(new Error('the agent is not answering')) : later(M.health || { agent: 'running', lastCheck: new Date(Date.now() - 4 * 60000).toISOString(), power: 'plugged', keptAwake: true })),
    StartAgent: () => { M.agentStarted = true; M.health = { ...(M.health || {}), agent: 'running' }; return later(null); },
    // catalogFails: how many times the catalog is lost on its way.
    Catalog: () => { if (M.catalogFails > 0) { M.catalogFails--; return Promise.reject(new Error('Load failed')); } return later(M.catalog); },
    SavingsRows: () => later(M.savingsRows || []),
    FreeSoftware: () => later(M.freeSoftware || []),
    SetFreeSoftware: (replaces, used) => { (M.freeSet ||= []).push([replaces, used]); return M.freeFails ? Promise.reject(M.freeFails) : later(null); },
    // subLogos: the computer's answers to SubscriptionLogos, one per ask (the last again after); M.subLogosAsked counts them.
    SubscriptionLogos: () => { const n = M.subLogosAsked = (M.subLogosAsked || 0) + 1, a = M.subLogos || [{ on: false }]; return later(a[Math.min(n, a.length) - 1]); },
    AppGuide: (id) => later(M.guides?.[id] || {}),
    // statusDelay: a slow engine (ms); M.statusAnswered once it has answered.
    Status: () => (M.statusError ? Promise.reject(new Error(M.statusError)) : later(M.status, M.statusDelay).then((st) => { M.statusAnswered = true; return st; })),
    // lastStatus: the agent's last reading, lastStatusAge seconds old (default 20).
    LastStatus: () => later(M.lastStatus ? { status: M.lastStatus, at: new Date(Date.now() - (M.lastStatusAge ?? 20) * 1000).toISOString() } : null),
    Setup: () => later(M.setup),
    Settings: () => later(M.settings),
    Screen: () => later(M.screen || ''),
    Sections: () => { const on = (k) => !/^(false|no|off|0)$/i.test(M.saved?.[k] ?? M.sections?.[k] ?? ''); return later({ library: on('SHOW_LIBRARY'), finances: on('SHOW_FINANCES'), libraryUsed: !!M.sectionsUsed, financesUsed: !!M.sectionsUsed }); },
    Open: (url) => { M.opened = url; },
    SetAttention: (n) => { M.attention = n; },
    MarkSetupDone: () => later(M.setup),
    // An optional step marked not needed (or needed again): kept on the step, as data/setup.json keeps it.
    SkipSetupStep: (id, skip) => { M.setup = M.setup.map((s) => (s.id === id ? { ...s, skipped: skip || undefined, home: skip ? false : s.home } : s)); M.skippedSteps = { ...(M.skippedSteps || {}), [id]: skip }; return later(M.setup); },
    SetUpdatesPaused: (p) => { M.status.updates.paused = p; return later(M.status.updates); },
    SaveSettings: (values) => { M.saved = { ...(M.saved || {}), ...values }; return later(M.settings); },
    ChooseRoot: () => later(M.host),
    InstallRuntime() { M.installedRuntime = true; M.host = { ...M.host, runtimeInstalled: true, brew: false }; return later(null, 300); },
    StartRuntime() { M.host = { ...M.host, runtimeOK: true, runtimeFound: 'OrbStack, engine 28.3.0' }; return later(null); },
    CreateHomelab() { M.host = { ...M.host, rootOK: true, kit: false, root: M.host.newRoot }; return later(M.host); },
    Plan(tokens, filled = {}) {
      M.planSent = { ...filled };
      const running = new Set(M.status.apps.filter((a) => a.state === 'running').map((a) => a.id));
      const start = [];
      const added = {};
      const waiting = [];
      for (const id of tokens) {
        const preset = M.catalog.presets.find((p) => p.id === id || p.token === id);
        for (const a of preset ? preset.apps : [id]) {
          // As homelab plan does: a setting .env holds already is not asked for again.
          const needs = (x) => (appByID(x).inputs || []).filter((k) => !filled[k] && !(M.settings || []).some((s) => s.key === k && s.set));
          const dep = (appByID(a).dependsOn || []).find((d) => needs(d).length);
          // M.byHand: apps this computer installs itself (Jellyfin on a Mac without Homebrew), and the plan's words.
          if (M.byHand?.[a]) { waiting.push({ app: a, reason: M.byHand[a] }); continue; }
          if (dep) { waiting.push({ app: dep, reason: `set ${needs(dep).join(', ')} in .env first` }, { app: a, reason: `waits for ${dep}` }); continue; }
          if (needs(a).length) { waiting.push({ app: a, reason: `set ${needs(a).join(', ')} in .env first` }); continue; }
          for (const dep of appByID(a).dependsOn || []) if (!running.has(dep) && !start.includes(dep)) { start.push(dep); added[dep] = a; }
          if (!running.has(a) && !start.includes(a)) start.push(a);
        }
      }
      return later({
        ready: true, requested: tokens, added, notes: [], start,
        skips: [...tokens.filter((id) => running.has(id)).map((id) => ({ app: id, reason: 'already running' })), ...waiting],
        // Where an app fills a folder, as the computer words it (install's storesWords): Frigate's recordings.
        portChanges: [], folders: [], networks: [], problems: [],
        warnings: start.includes('frigate') ? ["Frigate's recordings go to /Volumes/Media/frigate, on a drive with 1.6 TB free; Settings › Frigate picks another folder."] : [],
        envChanges: start.flatMap((id) => (M.envFor[id] || []).map((key) => ({ key, secret: /SECRET|PASSWORD|TOKEN|KEY/.test(key), value: '' }))),
      });
    },
    // What Compose prints, as the app reads it (internal/progress): each
    // app downloads, then is set up and starts, a little apart.
    async playApps(ids) {
      const name = (id) => appByID(id).name;
      const u = (id, stage, words, percent = -1, done = false) => emit('job:app', { app: id, name: name(id), stage, words, percent, done });
      for (const p of [0, 35, 70, 100]) {
        ids.forEach((id, i) => u(id, 'downloading', `Downloading · ${Math.min(100, p + i * 10)}%`, Math.min(100, p + i * 10)));
        await later(null, 90);
      }
      for (const id of ids) { u(id, 'starting', 'Starting'); await later(null, 90); }
      for (const id of ids) { u(id, 'running', 'Running', -1, true); await later(null, 60); }
    },
    async Install(tokens, filled = {}) {
      (M.installed ||= []).push(...tokens);
      // What the install was sent to write into .env: a key left as it was is never in it.
      M.installSent = { ...filled };
      const steps = [['env'], ['folders'], ['start', tokens]];
      for (const [i, [name, apps]] of steps.entries()) {
        emit('progress', { step: i + 1, steps: steps.length, name, apps, done: false });
        if (name === 'start') await this.playApps(apps.filter((id) => !M.byHand?.[id] && !(M.status.apps || []).some((a) => a.id === id && a.state === 'running')));
        await later(null, 300);
        emit('progress', { step: i + 1, steps: steps.length, name, apps, done: true });
      }
      return tokens.map((id) => ({ id, name: appByID(id).name, url: M.urls[id], next: appByID(id).next }));
    },
    // actionDelay: a slow runtime (ms); actionError: the action fails with it.
    async AppAction(id, action) {
      M.actionDone = false;
      emit('cli:log', `$ homelab ${action} ${id}`);
      for (const line of M.actionLog[action] || []) { await later(null, 120); emit('cli:log', line.replace('%s', id)); }
      if (M.actionDelay) await later(null, M.actionDelay);
      M.actionDone = true;
      if (M.actionError) throw new Error(M.actionError);
      // Which app got which action, in order (the yellow pills' tests); a restart applies new settings, as
      // homelab restart does since Dec 1.
      (M.acted ||= []).push([id, action]);
      if (action === 'restart') M.status = { ...M.status, apps: M.status.apps.map((a) => (a.id === id ? { ...a, settingsChanged: false } : a)) };
      // stops: Stop is kept as homelab stop keeps it; without, the app runs on (checks of the press alone).
      if (action === 'stop' && M.stops) M.status = { ...M.status, stopped: { ...M.status.stopped, [id]: { since: new Date().toISOString() } }, apps: M.status.apps.map((a) => (a.id === id ? { ...a, state: 'stopped', health: '', since: undefined } : a)) };
      if (action === 'start' || action === 'wake') {
        const { [id]: _, ...stopped } = M.status.stopped || {};
        M.status = { ...M.status, stopped, apps: M.status.apps.map((a) => (a.id === id ? { ...a, state: 'running', health: 'healthy', asleep: false } : a)) };
      }
    },
    // Stop for a while: kept as homelab stop --until keeps it (M.stoppedUntil lists each).
    async StopUntil(id, until) {
      emit('cli:log', `$ homelab stop ${id} --until ${until}`);
      (M.stoppedUntil ||= []).push({ id, until });
      M.status = { ...M.status, stopped: { ...M.status.stopped, [id]: { since: new Date().toISOString(), until } }, apps: M.status.apps.map((a) => (a.id === id ? { ...a, state: 'stopped', health: '', since: undefined } : a)) };
    },
    Logs: (id) => later(M.logs[id] || M.logs.default),
    // What was done (internal/history): newest first, by app and search.
    History: (app, search, before) => {
      const q = (search || '').trim().toLowerCase();
      const all = (M.history || []).filter((e) => (!app || e.app === app) && (!q || [e.text, e.app || '', e.who].some((s) => s.toLowerCase().includes(q))) && (!before || e.id < before));
      return later(all.sort((a, b) => b.id - a.id));
    },
    AppIcon: (id) => later(M.icons?.[id] || ''),
    Explainer: () => later(M.explainer || ''),
    LogProblems: (id) => later(M.logProblems?.[id] || { app: id, name: id, problems: [], help: '' }),
    // Drop anything: M.drop is the box as it stands; Choose files… adds M.dropChosen; M.dropSays is what became of each,
    // by name (a word that isn't one is why it failed); a key with "bad" in it is refused.
    DropBox: () => later(M.drop || { files: [], needsKey: false, immichUrl: '' }),
    DropChoose: () => { M.drop = { needsKey: false, immichUrl: 'http://localhost:8013', ...M.drop, files: [...(M.drop?.files || []), ...(M.dropChosen || [])] }; return later(M.drop); },
    DropOff: (id) => { M.drop = { ...M.drop, files: (M.drop?.files || []).filter((f) => id && f.id !== id) }; return later(M.drop); },
    DropSend: (id, to) => {
      const f = M.drop.files.find((x) => x.id === id), said = M.dropSays?.[f.name];
      (window.dropSent ||= []).push([f.name, to]);
      if (f.files) setTimeout(() => emit('drop:step', { id, done: Math.round(f.files / 3) }), 40);
      if (typeof said === 'string') return new Promise((_, no) => setTimeout(() => no(said), 60));
      M.drop = { ...M.drop, files: M.drop.files.filter((x) => x.id !== id) };
      return later({ added: f.files || 1, had: 0, skipped: 0, ...said }, M.dropWait ?? 60);
    },
    DropStop: () => { window.dropStopped = true; return later(null); },
    DropKey: (key) => {
      if (key.includes('bad')) return Promise.reject('Immich doesn’t know that key: copy a new one from its Account settings');
      M.drop = { ...M.drop, needsKey: false };
      return later(M.drop, 100);
    },
    // Add files on the web page: M.addPlaces is where each goes, by name; M.addLost how many parts get through before the
    // link is lost once; M.addSays as dropSays.
    AddPlaces: (names) => later({ files: names.map((n) => M.addPlaces?.[n] || { to: [], wants: '' }), needsKey: !!M.addNeedsKey }),
    AddPart: (p) => {
      const got = (window.addParts ||= []);
      if (M.addLost === got.length && !window.addLost) { window.addLost = true; return Promise.reject("The homelab can't be reached from here: at home, or with Tailscale on, it can."); }
      got.push({ id: p.id, name: p.name, at: p.at, size: p.size, bytes: atob(p.data).length });
      return later(p.id || 'up-' + p.name, 30);
    },
    AddSend: (id, to) => { (window.addSent ||= []).push([id, to]); return later({ added: 1, had: 0, skipped: 0, ...M.addSays?.[id.slice(3)] }, 60); },
    AddOff: (id) => { (window.addOff ||= []).push(id); return later(null); },
    AddKey: (key) => { if (key.includes('bad')) return Promise.reject('Immich doesn’t know that key: copy a new one from its Account settings'); M.addNeedsKey = false; return later(null, 60); },
    // Ask: M.ask is the box as it stands, M.askSays what a question comes to; a key with "bad" in it is refused.
    AskState: () => later({ with: '', name: '', ollama: false, asked: 0, dollars: 0, limit: 5, ...M.ask }),
    SetAsk: (set) => {
      (window.askSet ||= []).push(set);
      const key = set.paste || '';
      if (set.paste !== undefined && (key.includes('bad') || !/^(sk-|AIza)/.test(key))) return Promise.reject(key.includes('bad') ? 'that key doesn’t work' : 'that isn’t a Claude, OpenAI or Google key');
      const who = set.ollama ? ['ollama', 'Ollama'] : key.startsWith('sk-ant-') ? ['claude', 'Claude'] : key.startsWith('AIza') ? ['google', 'Google'] : ['openai', 'OpenAI'];
      M.ask = { ...M.ask, ...(set.forget ? { with: '', name: '' } : set.limit != null ? { limit: set.limit } : { with: who[0], name: who[1], asked: 1, dollars: 0.01 }) };
      return later({ ollama: false, asked: 0, dollars: 0, limit: 5, ...M.ask }, 200);
    },
    Ask: (question, categories) => {
      (window.asked ||= []).push([question, categories]);
      if (M.askFails) return Promise.reject(M.askFails);
      return later({ what: 'spent', categories: [], payee: '', from: '', to: '', compare: false, ...M.askSays }, 200);
    },
    ExplainLogs: (id) => later(M.explained?.[id] || 'The log looks normal.', 300),
    // backupsError: Backups fails with it (a database that can't be read, a computer that can't be reached).
    Backups: () => (M.backupsError ? Promise.reject(new Error(M.backupsError)) : later(M.backups)),
    // Devices on the tailnet: none unless a case gives them (Tailscale not running).
    TailnetDevices: () => (M.tailnetDevices ? later(M.tailnetDevices) : Promise.reject(new Error('Tailscale is not running'))),
    DuplicatiJobs: () => (M.duplicatiError ? Promise.reject(new Error(M.duplicatiError)) : later(M.duplicatiJobs || [])),
    EmptyTrash: (drive) => (M.trashFails ? Promise.reject(new Error(M.trashFails)) : later(null).then(() => { (M.trashEmptied ||= []).push(drive); M.host = { ...M.host, disks: M.host.disks.map((d) => (d.name === drive ? { ...d, held: (d.held || []).filter((h) => !h.library) } : d)) }; })),
    DeleteAside: (app, id) => (M.asideFails ? Promise.reject(new Error(M.asideFails)) : later(null).then(() => { (M.asideDeleted ||= []).push(`${app}/${id}`); M.backups = { ...M.backups, asides: M.backups.asides.filter((a) => a.app !== app || a.id !== id) }; })),
    // The library's copy on another drive: M.secondCopy is how it is, M.copyAsked what was asked of it, M.copyFails its answer.
    SecondCopy: () => later(M.secondCopy || { on: false, connected: false, folders: [], choices: [], drives: [], running: false }),
    SetSecondCopy: (drive, folders) => copyAsked(['set', drive, ...folders], () => { const d = M.secondCopy.drives.find((x) => x.path === drive); return { on: true, connected: true, folders, drive: d.internal ? '' : d.name, last: M.secondCopy.on ? M.secondCopy.last : null }; }),
    SecondCopyOff: () => copyAsked(['off'], () => ({ on: false, folders: [], last: null, problem: '', kind: '' })),
    StopSecondCopy: () => copyAsked(['stop'], () => ({ running: false, doing: null, problem: 'stopped', kind: 'stopped' })),
    // M.copyLong: one that is being made until it is stopped, as the real one answers only then.
    MakeSecondCopy: (letGo) => M.copyLong ? new Promise((done) => { M.secondCopy = { ...M.secondCopy, running: true, doing: { beat: new Date().toISOString(), folder: 'music', done: 1e9, total: 4e9 } }; const t = setInterval(() => { if (!M.secondCopy.running) { clearInterval(t); done(null); } }, 50); }) : copyAsked(['make', String(letGo)], () => ({ problem: '', kind: '', last: { ...M.secondCopy.last, at: new Date().toISOString(), held: [] } })),
    BackupGaps: () => (M.duplicatiError ? Promise.reject(new Error(M.duplicatiError)) : later(M.backupGaps || [])),
    Alerts: () => later(M.alerts || []),
    AlertLog: () => later(M.alertLog || []),
    // This device's notifications (serve_phone_push.go): M.pushed what SetPush was sent, M.pushFails its answer.
    Push: (make) => { if (make) M.pushKey = 'BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4'; return later({ on: !!M.pushSub, key: M.pushKey }); },
    // Settings › Alerts (internal/alertset): M.alertSets what was sent, M.alertFails its refusal.
    // M.alertsJustAfter: answered the moment the alerts sent are drawn, before their list has begun to listen.
    AlertSettings: () => (M.alertsJustAfter ? new Promise((done) => {
      const drawn = () => document.querySelector('#alertHistoryCard .alertlist li');
      if (drawn()) return done(alertView());
      const o = new MutationObserver(() => { if (drawn()) { o.disconnect(); done(alertView()); } });
      o.observe(document.body, { childList: true, subtree: true });
    }) : later(alertView())),
    SetAlerts(c) {
      (M.alertSets ??= []).push(c);
      if (M.alertFails) return Promise.reject(new Error(M.alertFails));
      const v = alertView();
      if (c.choice) v.kinds.find((k) => k.id === c.kind).choice = c.choice;
      for (const k of ['screen', 'screenSound', 'quiet', 'summaryHour']) if (c[k] !== undefined) v[k] = c[k];
      if (c.pause !== undefined) v.pausedUntil = c.pause ? new Date(Date.now() + (c.pause < 0 ? 8 : c.pause) * 3600e3).toISOString() : undefined;
      if (c.alerts) Object.assign(v.devices.find((d) => d.id === c.device), c.alerts);
      return later(JSON.parse(JSON.stringify(v)));
    },
    SetMyAlerts(a) { (M.alertSets ??= []).push({ mine: a }); Object.assign(alertView().devices.find((d) => d.me), a); return later(JSON.parse(JSON.stringify(alertView()))); },
    TestAlert: (kind) => { (M.alertTests ??= []).push(kind); return later(null); },
    SetPush: (sub, quiet) => { (M.pushed ??= []).push({ endpoint: sub?.endpoint || null, quiet: !!quiet }); if (sub && M.pushFails) return Promise.reject(new Error(M.pushFails)); M.pushSub = sub; return later(null); },
    // privacy: qBittorrent's page's Downloads are private (wiring.Privacy); none: it can't be read.
    DownloadsPrivate: () => (M.privacy ? later(M.privacy) : Promise.reject(new Error('qBittorrent is not installed'))),
    Protection: () => (M.protection ? later(M.protection) : Promise.reject(new Error('CrowdSec and the proxy are not both running'))),
    ClearStopped: () => { M.protection = { ...M.protection, todayGroups: [], cleared: new Date().toISOString() }; return later(M.protection); },
    // Decypharr's Links card: none (it can't be read) unless a case gives it; linksMs holds it back.
    Links: () => (M.links ? later(M.links, M.linksMs) : Promise.reject(new Error('Decypharr is not running'))),
    // Try one film: the library's links (films), as homelab links stream --find answers; Homelab's player-move and
    // player-back give one to the player or take it back. filmsMs holds the look back.
    PlayerFilms: async (words) => {
      await later(null, M.filmsMs ?? 100);
      if (!M.films) throw new Error('the drive is away');
      const hit = M.films.filter((f) => (words ? f.name.toLowerCase().includes(words.toLowerCase()) : f.own));
      return { films: structuredClone(hit.slice(0, 20)), more: Math.max(0, hit.length - 20) };
    },
    // Best versions: none unless a case gives it (best); bestFails: why it can't be turned on.
    BestVersions: () => (M.best ? later(M.best) : Promise.reject(new Error('Decypharr is not running'))),
    LookAgain: () => {
      if (M.bestFails) return Promise.reject(new Error(M.bestFails));
      (M.bestSet ||= []).push('again');
      M.best = { ...M.best, status: { ...M.best.status, waiting: M.best.status.waiting.map((w) => (w.coming ? w : { ...w, next: '0001-01-01T00:00:00Z' })) } };
      return later(M.best, 100);
    },
    SetBestVersions: (on) => {
      if (M.bestFails) return Promise.reject(new Error(M.bestFails));
      (M.bestSet ||= []).push(on);
      M.best = { ...M.best, on };
      return later(M.best, 100);
    },
    // Free up space (best.status.space), kept in spaceSet as it was asked.
    ...Object.fromEntries([['FreeUpSpace', (s) => ({ running: true, episodes: 48, swapped: 0, stay: 0, freed: 0 })], ['StopFreeUpSpace', () => ({ running: false, stopped: true })], ['EmptyRecycleBin', (s) => ({ bin: { ...s.bin, size: 0 } })]].map(([m, to]) => [m, (...a) => {
      if (M.spaceFails) return Promise.reject(new Error(M.spaceFails));
      (M.spaceSet ||= []).push([m, ...a]);
      const st = M.best.status;
      M.best = { ...M.best, status: { ...st, space: { ...st.space, ...to(st.space) } } };
      return later(M.best, 100);
    }])),
    // Syncthing's and CouchDB's Notes card: none (it can't be read) unless a case gives it; notesMs holds it back.
    Notes: () => (M.notes ? later(M.notes, M.notesMs) : Promise.reject(new Error('Syncthing is not running'))),
    AddNotesVault: (name, via) => {
      const st = M.notes.status;
      M.added = [...(M.added || []), [name, via]];
      const vault = { name, via, state: 'up_to_date', devices: [], conflicts: 0, two_syncs: false, address: via === 'livesync' ? 'https://homelab.tail1234.ts.net:5984' : '' };
      M.notes = { ...M.notes, status: { ...st, vaults: [...st.vaults, vault] } };
      return later(null, 300);
    },
    AcceptNotesDevice: (id) => {
      const st = M.notes.status;
      M.accepted = [...(M.accepted || []), id];
      M.notes = { ...M.notes, status: { ...st, pending_devices: st.pending_devices.filter((p) => p.id !== id) } };
      return later(null);
    },
    // Ad blocking, on unless a check says otherwise (M.ads); a pause ends by itself, as AdGuard Home's does. adsFail refuses a change.
    AdBlocking: () => {
      if (M.ads?.until && Date.parse(M.ads.until) <= Date.now()) M.ads = { on: true };
      M.adsAsked = (M.adsAsked || 0) + 1;
      return later({ on: true, ...M.ads });
    },
    PauseAdBlocking: (minutes) => {
      M.adsSet = [...(M.adsSet || []), minutes];
      if (M.adsFail) return Promise.reject(new Error(M.adsFail));
      M.ads = minutes ? { on: false, until: new Date(Date.now() + minutes * 60000).toISOString() } : { on: true };
      return later(M.ads);
    },
    // How many play something from an app (M.playing, by app): nobody unless a check says so.
    Playing: (app) => later(M.playing?.[app] || 0),
    HomeDNS: () => (M.homeDNS ? later(M.homeDNS) : Promise.reject(new Error('AdGuard Home is not running'))),
    // Status's Downloads card (arr item 6): none unless a check gives one (M.downloads).
    Downloads: () => later(M.downloads || { apps: false, line: '' }),
    // The Mac's Login Items: loginItemOff, Homelab Wizard is switched off there; loginItemAllowed, it was switched on since.
    LoginItemOff: () => later(!!M.loginItemOff),
    UseLoginItem: (show) => {
      (M.loginItemTries ||= []).push(show);
      if (M.loginItemWhy) return Promise.reject(new Error(M.loginItemWhy)); // macOS refused, for a reason of its own
      if (M.loginItemAllowed) M.loginItemOff = false;
      return later(!!M.loginItemAllowed);
    },
    TrayAtLogin: () => later(!!M.trayAtLogin),
    SetTrayAtLogin: (on) => { M.trayAtLogin = on; return later(null); },
    Answers: () => later(M.answers || {}),
    Appearance: () => later({ theme: 'system', accent: '', contrast: 'system', layout: 'classic', icon: '', motion: 'system', transparency: 'system', ...M.look }),
    // Counted, for the smoke: the window itself is the app's.
    WayIntoPocketID: () => later(M.wayIn || { link: 'https://id.example.test/setup' }),
    TitleDoubleClick: () => { M.titleClicks = (M.titleClicks || 0) + 1; return later(null); },
    SetAppearance: (look) => { M.look = look; return later(look); },
    // Offered only by the Linux AppImage (mock: menuEntry set).
    MenuEntry: () => later(M.menuEntry ? { available: true, added: !!M.menuEntry.added } : { available: false, added: false }),
    SetMenuEntry: (on) => { M.menuEntry = { added: on }; return later(null); },
    // Snooze a failing check's alerts: kept on the watchdog's summary, as the app does.
    SnoozeCheck: (check, hours) => { const w = M.watchdog || {}; const z = { ...(w.snoozed || {}) }; if (hours) z[check] = new Date(Date.now() + hours * 36e5).toISOString(); else delete z[check]; M.watchdog = { ...w, snoozed: z }; return later(null); },
    // The computer's free space and power, the machine card a phone reads (core.Machine).
    Machine: () => later(M.machine || { free: 412e9, total: 994e9, low: false, power: 'plugged', keptAwake: true }),
    Watchdog: () => later(M.watchdog || { lastRun: '0001-01-01T00:00:00Z', checks: 0, failing: [], pending: 0 }),
    // Home's Check now: the watchdog's checks at once (M.checkNow is what they find; the last run's, else), taking
    // M.checkNowMs; M.checkNowError fails it.
    CheckNow: () => {
      M.checkNowRan = (M.checkNowRan || 0) + 1;
      if (M.checkNowError) return later(null, M.checkNowMs ?? 600).then(() => { throw new Error(M.checkNowError); });
      M.watchdog = { ...(M.checkNow || M.watchdog || { lastRun: '0001-01-01T00:00:00Z', checks: 0, failing: [], pending: 0 }), checked: new Date().toISOString() };
      return later(M.watchdog, M.checkNowMs ?? 600);
    },
    MacCheck: () => (M.macCheckError ? Promise.reject(new Error(M.macCheckError)) : later('Homelab Wizard 1.2.3 mac-check, darwin\nISSUE-0193  ok  3 jobs ran')),
    RevealReport: () => later(null),
    RecoveryKit: () => later(null),
    // homelab uninstall: its plan for the options picked, then its run.
    UninstallPlan: (o) => later(['Uninstall the homelab', '  • stop and remove every app\'s containers, and the images they use',
      ...(o.folder ? ['  ! DELETE the homelab folder /Users/anna/Homelab, with .env'] : o.data ? ['  ! DELETE the apps\' data'] : []),
      ...(o.backups ? ['  ! DELETE the backups in /Volumes/Backup/Homelab Backups', '  • keep /Users/anna/Library/CloudStorage/ProtonDrive-anna/Homelab Kopia: it is in Proton Drive'] : []),
      ...(o.everythingElse ? ['  ! DELETE EVERYTHING ELSE in OrbStack'] : []), '  • keep the media drive'].join('\n')),
    Uninstall: async (o) => {
      M.uninstalled = o;
      for (const line of ['$ homelab uninstall --apply', '  ✓ removed homelab_core', '  ✓ removed the scheduled jobs', '\n  Left for you: OrbStack itself (drag it to the Trash),\n  and anything outside this machine: Cloudflare\'s tunnel and DNS records, the apps your phones point at this machine.']) { await later(null, 60); emit('cli:log', line); }
      return null;
    },
    EmailReport: () => later(null),
    // Homelab Wizard's own update, from the web page: M.wizard, gone in a moment after UpdateWizard (M.wizardError: refused).
    // wizardSteps: what each look answers on the way ({ step, percent }, { error }, or 'away'). The page opens again
    // once it is in, so that it is in is kept past the mock (sessionStorage).
    WizardUpdate: () => {
      const at = M.wizardGoing && (M.wizardSteps || []).shift();
      if (at === 'away') return later(null).then(() => { throw Object.assign(new Error('away'), { name: 'Away' }); });
      if (at) return later({ ...M.wizard, ...at });
      if (M.wizardGoing && !M.wizardStays) wizardIn();
      return later(sessionStorage.getItem('mock.wizard') ? { ready: false } : M.wizard || { ready: false });
    },
    UpdateWizard: () => { if (M.wizardError) return Promise.reject(new Error(M.wizardError)); M.wizardAsked = (M.wizardAsked || 0) + 1; M.wizardGoing = true; return later(null, 400); },
    LastCrash: () => later(M.crashSeen ? null : M.crash || null),
    CrashSeen() { M.crashSeen = true; return later(null); },
    PendingAppUpdate: () => later(M.pendingUpdate || null),
    SetInstallOnQuit: (on) => { M.installOnQuit = on; if (M.update) M.update = { ...M.update, installOnQuit: on }; return later(null); },
    // downloadSteps: the percents its download reports (app:download) before it is in place.
    InstallAppUpdate: async () => {
      for (const p of M.downloadSteps || []) { await later(null, 200); emit('app:download', { done: p * 1000, total: 100000, percent: p }); }
      await later(null, M.downloadSteps ? 400 : 0);
      M.appInstalled = true;
      return null;
    },
    UpgradeCheck: () => (M.upgrade ? later(M.upgrade) : Promise.reject(new Error('not a git checkout'))),
    // The update (app/updates.go): M.update is what the last look found;
    // M.looks counts the looks, M.updateFails makes Update now stop.
    UpdateState: () => later(updateState()),
    LookForUpdates: (now) => { M.looks = (M.looks || 0) + 1; M.looksNow = (M.looksNow || 0) + (now ? 1 : 0); return later(updateState()); },
    ClearUpdated: () => { if (M.update) M.update = { ...M.update, updated: undefined, notInstalled: undefined }; return later(null); },
    UpdateNow: async () => {
      const u = updateState();
      if (u.state !== 'ready') throw new Error('no update is ready');
      M.updating = true;
      if (u.files) {
        emit('update:step', { step: 'files', percent: 5 });
        for (const line of ['$ homelab upgrade --apply', 'Homelab files', '  → 3 change(s) on origin/main:', '  ✓ now at origin/main']) { await later(null, 60); emit('cli:log', line); }
      }
      M.updateRuns = (M.updateRuns || 0) + 1;
      if (M.updateWaits) { emit('update:step', { step: 'wait', percent: 5 }); await later(null, M.updateWaits); emit('update:step', { step: 'files', percent: 5 }); }
      for (const a of M.updateApps || []) { emit('job:app', a); await later(null, 500); }
      if (M.updateFails) {
        emit('cli:log', '  ✗ ' + M.updateFails);
        emit('update:step', { step: 'failed', percent: 0, error: M.updateFails });
        throw new Error(M.updateFails);
      }
      if (u.app) {
        emit('update:step', { step: 'app', percent: 60 });
        for (const p of M.downloadSteps || []) { await later(null, 200); emit('app:download', { done: p * 1000, total: 100000, percent: p }); }
        await later(null, 100);
        M.appInstalled = true; // the window quits here and opens on the new version
        return null;
      }
      if (!M.updateNeverEnds) M.update = { ...u, state: '', files: 0, notes: [], updated: { version: u.version, notes: u.notes, news: u.news, at: new Date().toISOString() } };
      emit('update:step', { step: 'done', percent: 100 });
      return null;
    },
    // A series (usageSeries) gives each call the next sample, for the power card's lines.
    Usage: () => later(M.usageSeries ? M.usageSeries[(M.usageAt = (M.usageAt ?? -1) + 1) % M.usageSeries.length] : M.usage || []),
    ReleaseNotes: (id) => (M.releaseNotes?.[id] ? later(M.releaseNotes[id], 300) : Promise.reject(new Error('GitHub answered 503 Service Unavailable'))),
    Month: (month) => {
      if (M.monthError) return Promise.reject(new Error(M.monthError));
      const months = M.months || {}, list = Object.keys(months).sort().reverse(), m = month || list[0] || '2026-12';
      return later({ months: list, report: months[m] || { month: m, days: 0, of: 0, checks: 0, passed: 0, down: [], nights: 0, nightsFailed: 0, tests: 0, testsFailed: 0, updates: 0, updated: [], undone: [], healed: 0, saved: 0 } });
    },
    NetSpeed: () => (M.netSpeedError ? Promise.reject(new Error(M.netSpeedError)) : later(M.netSpeed || { usual: { day: '', down: 0, up: 0 }, days: [] })),
    PrintMonth: (month, html) => { (M.printed ??= []).push({ name: month, html }); return later(null); },
    SavingsHistory: () => later(M.savingsHistory || []),
    // Finances: the example household read forward (finance.json, from internal/finance's TestPreview); a save keeps the plan as typed.
    // financesConflict: the first save is refused as if another device had saved first (its cushion 750).
    Finances: () => { M.financesReads = (M.financesReads || 0) + 1; return M.financesError ? Promise.reject(new Error(M.financesError)) : later(M.finances || { plan: { people: [], accounts: [], payments: [], cushion: 0 }, today: '2026-10-30', checking: '', periods: [], days: [] }); },
    SaveFinances: (plan) => {
      if (M.financesConflict) {
        M.financesConflict = false;
        M.finances = { ...M.finances, plan: { ...M.finances.plan, ...(M.financesElsewhere || { cushion: 750 }) } };
        return later(null).then(() => { throw new Error('Finances were changed on another device after this was read. The latest is shown now: check your change and save it again'); });
      }
      (M.financesSaved ??= []).push(plan); M.finances = { ...(M.finances || { today: '2026-10-30', checking: '', periods: [], days: [] }), plan }; return later(M.finances); },
    // Try a change: the plan tried is kept in tried; the year ahead comes back $100 lower a month for each payment it
    // adds, and the plan's own for any other change (finance.ProjectWith's own sums are internal/finance's tests').
    TryFinances: (plan) => {
      (M.tried ??= []).push(plan);
      const base = M.finances || {};
      const more = (plan.payments || []).length - (base.plan?.payments || []).length;
      const off = (accounts, by) => (accounts ? { ...accounts, [base.checking]: accounts[base.checking] - by } : accounts);
      return later({ ...base, plan, periods: (base.periods || []).map((p, i) => ({ ...p, left: p.left - 100 * more * i, accounts: off(p.accounts, 100 * more * i) })), months: (base.months || []).map((m, i) => ({ ...m, end: m.end - 100 * more * (i + 1), low: m.low - 100 * more * (i + 1), accounts: off(m.accounts, 100 * more * (i + 1)) })) });
    },
    // The demo's household (demo.json, from TestPreview): each call it was asked with, and a change to it as sent.
    FinancesDemo: async (plan, ledger) => {
      (M.demoAsked ??= []).push([plan, ledger]);
      const d = M.demo;
      if (!plan.accounts?.length) return structuredClone(d);
      return later({ view: { ...d.view, plan: { ...plan, rev: 'demo' } }, ledger: { ...ledger, rev: 'demo', transactions: (ledger.transactions || []).map((t, i) => ({ ...t, id: t.id || 'new' + i })) } });
    },
    // The ledger: a week of what actually happened to the example household (ledger.json, from internal/finance's
    // TestPreview, with finance.json read forward from it); ledger: null for none yet; ledgerConflict: the first save is
    // refused as another device's would be.
    FinancesLedger: () => (M.ledgerError ? Promise.reject(new Error(M.ledgerError)) : later(M.ledger || { rev: 'new', transactions: [] }, M.ledgerMs)),
    // Receipts kept (receiptsSaved, each data URL sent) and read back by name (receipts, name → data URL).
    SaveFinancesReceipt: (url) => {
      (M.receiptsSaved ??= []).push(url);
      const name = String(M.receiptsSaved.length).padStart(32, '0') + (url.startsWith('data:application/pdf') ? '.pdf' : '.jpg');
      (M.receipts ??= {})[name] = url;
      return later(name);
    },
    // What a receipt's photo says: receiptSays, or nothing read.
    ReadFinancesReceipt: (name) => { (M.receiptsRead ??= []).push(name); return M.receiptProblem ? later(null).then(() => { throw new Error(M.receiptProblem); }) : later(M.receiptSays || { read: false }); },
    FinancesReceipt: (name) => (M.receipts?.[name] ? later(M.receipts[name]) : later(null).then(() => { throw new Error(`the receipt ${name} is not kept here any more`); })),
    // The bank through SimpleFIN (opt-in) or Plaid (plaidBanks, plaidKeys; signedIn ends a sign-in, plaidOpened counts the pages opened): connected when bankOn; Connect takes a setup code (bankCodeProblem: why SimpleFIN
    // refused it; each code kept in bankCodes); a read gives bankRead, or the example's two accounts; Turn off forgets it.
    // Sync now: bankQuick is how the bank stands ({on, last, again}); bankNew what a read brings in, bankSyncProblem why it can't; each read counted in bankSyncs.
    FinancesSync: (read) => {
      if (!read) return later({ on: false, added: 0, pending: 0, again: false, ...M.bankQuick });
      M.bankSyncs = (M.bankSyncs || 0) + 1;
      if (M.bankSyncProblem) return later(null).then(() => { throw new Error(M.bankSyncProblem); });
      const fresh = M.bankNew || [];
      M.bankNew = [];
      if (fresh.length) M.ledger = { ...M.ledger, transactions: [...(M.ledger?.transactions || []), ...fresh] };
      return later({ on: true, last: new Date().toISOString(), added: fresh.length, pending: 0, again: !!M.bankQuick?.again });
    },
    FinancesBank: () => later(bankState()),
    FinancesConnectBank: (code) => {
      (M.bankCodes ??= []).push(code);
      if (M.bankCodeProblem) return later(null).then(() => { throw new Error(M.bankCodeProblem); });
      M.bankOn = true; M.bankRefused = false;
      return later(bankState());
    },
    FinancesReadBank: () => {
      M.bankReads = (M.bankReads || 0) + 1;
      return later(M.bankRead || { accounts: [
        { id: 'ACT-1', name: 'TOTAL CHECKING', bank: 'Chase', currency: 'USD', balance: 2600.1, balanceDate: '2026-10-29', transactions: [
          { id: 'SF-1', date: '2026-10-27', amount: -14.25, payee: 'SQ *BLUE BOTTLE 0423 OAKLAND CA' },
          { id: 'SF-2', date: '2026-10-28', amount: -61.4, payee: 'TRADER JOE S #123 QPS' },
        ] },
        { id: 'ACT-2', name: 'FREEDOM', bank: 'Chase', currency: 'USD', balance: -512.3, balanceDate: '2026-10-29', transactions: [
          { id: 'SF-3', date: '2026-10-28', amount: -23.99, payee: 'NETFLIX.COM' },
        ] },
      ] });
    },
    FinancesTurnOffBank: () => { M.bankOn = false; return later(bankState()); },
    FinancesPlaidKeys: (client, secret) => { M.plaidKeys = !!client && !!secret; return later(bankState()); },
    FinancesPlaidSignIn: (id) => { (M.plaidOpened ??= []).push(id); M.signedIn = false; return later('https://secure.example.test/hl/1'); },
    FinancesPlaidCheck: () => {
      if (!M.signedIn) return later({ over: false, names: [], state: bankState() });
      const id = M.plaidOpened.at(-1);
      if (id) M.plaidBanks.find((b) => b.id === id).again = false;
      else (M.plaidBanks ??= []).push({ id: 'ins_9', name: 'American Express' });
      return later({ over: true, names: id ? [] : ['American Express'], state: bankState() });
    },
    FinancesPlaidDisconnect: (id) => { M.plaidBanks = M.plaidBanks.filter((b) => b.id !== id); return later(bankState()); },
    // Firefly III's balances (firefly: [{ name, balance, currency }]); fireflyProblem: why it could not be read.
    FinancesFromFirefly: () => (M.fireflyProblem ? later(null).then(() => { throw new Error(M.fireflyProblem); }) : later(M.firefly || [])),
    FinancesFromGhostfolio: () => (M.ghostfolioProblem ? later(null).then(() => { throw new Error(M.ghostfolioProblem); }) : later(M.ghostfolio || [])),
    // Investments' Read now: the plan as it is, with investedRead's accounts' holdings (or the example's), investUnmatched said
    // back, and how many accounts and holdings Ghostfolio has; investProblem: why Ghostfolio could not be read. Each read is counted in investReads.
    FinancesReadInvestments: () => {
      M.investReads = (M.investReads || 0) + 1;
      if (M.investProblem) return later(null).then(() => { throw new Error(M.investProblem); });
      const plan = { ...M.finances.plan, holdingsRead: new Date().toISOString(), accounts: (M.finances.plan.accounts || []).map((a) => (M.investedRead?.[a.id] ? { ...a, ...M.investedRead[a.id] } : a)) };
      M.finances = { ...M.finances, plan };
      // What Ghostfolio has (investAccounts, investHoldings): by default, what the plan's accounts hold.
      const held = plan.accounts.filter((a) => a.holdings?.length);
      return later({ view: M.finances, unmatched: M.investUnmatched || [], accounts: M.investAccounts ?? held.length + (M.investUnmatched || []).length, holdings: M.investHoldings ?? held.reduce((t, a) => t + a.holdings.length, 0) });
    },
    // Get the real logo: a website's icon (here an SVG drawn from its name, kept in logosFetched); one in noLogo has none.
    FinancesFetchLogo: (site) => {
      (M.logosFetched ??= []).push(site);
      const host = String(site).replace(/^https?:\/\//, '').replace(/\/.*$/, '').toLowerCase();
      if ((M.noLogo || []).includes(host)) return later(null).then(() => { throw new Error(`${host} has no logo it shares as a site icon: use your own image instead`); });
      // logoImage: the image the website gives instead (a data URL), e.g. a tiny favicon.
      if (M.logoImage) return later({ image: M.logoImage, from: `https://${host}/favicon.ico` });
      const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="14" fill="#2a6f4f"/><text x="32" y="41" font-size="22" text-anchor="middle" fill="#fff" font-family="Arial">${host.slice(0, 3)}</text></svg>`;
      return later({ image: 'data:image/svg+xml;base64,' + btoa(svg), from: `https://${host}/apple-touch-icon.png` });
    },
    // The logo service (Logo.dev, with the household's key): off unless logoService; each round's asks kept in logoRounds;
    // a key or name in noLogo has none; what is found is drawn here, as Logo.dev's PNGs are, on nothing: its first letters in red.
    FinancesFindLogos: (asks) => {
      (M.logoRounds ??= []).push(asks);
      if (!M.logoService) return later({ on: false });
      const found = {}, asked = [];
      for (const a of asks.slice(0, 40)) {
        asked.push(a.key);
        if ((M.noLogo || []).includes(a.site || a.name)) continue;
        const c = document.createElement('canvas');
        c.width = c.height = 96;
        const g = c.getContext('2d');
        g.fillStyle = '#c0392b';
        g.font = 'bold 56px Arial';
        g.textAlign = 'center';
        g.fillText(a.name.slice(0, 2), 48, 68);
        found[a.key] = c.toDataURL('image/png');
      }
      if (!asked.length) return later({ on: true });
      const plan = { ...M.finances.plan, logos: { ...found, ...(M.finances.plan.logos || {}) }, logosAsked: [...(M.finances.plan.logosAsked || []), ...asked], logosTried: [...(M.finances.plan.logosTried || []), ...asked] };
      M.finances = { ...M.finances, plan };
      return later({ on: true, view: M.finances });
    },
    // Investments' Add a holding: a ticker or a name looked up (symbols, or a few funds and companies; findProblem: why not),
    // and a buy or sale put into Ghostfolio (each kept in investAdded; a new account added to the plan; investAddProblem: why not).
    FinancesFindSymbol: (q) => {
      if (M.findProblem) return later(null).then(() => { throw new Error(M.findProblem); });
      const all = M.symbols || [
        { symbol: 'VTI', name: 'Vanguard Total Stock Market Index Fund ETF Shares', currency: 'USD', dataSource: 'YAHOO' },
        { symbol: 'VTIAX', name: 'Vanguard Total International Stock Index Fund Admiral Shares', currency: 'USD', dataSource: 'YAHOO' },
        { symbol: 'VOO', name: 'Vanguard S&P 500 ETF', currency: 'USD', dataSource: 'YAHOO' },
        { symbol: 'AAPL', name: 'Apple Inc.', currency: 'USD', dataSource: 'YAHOO' },
        { symbol: 'BTCUSD', name: 'Bitcoin', currency: 'USD', dataSource: 'COINGECKO' },
      ];
      const t = String(q).trim().toLowerCase();
      return later(t ? all.filter((s) => s.symbol.toLowerCase().startsWith(t) || s.name.toLowerCase().includes(t)) : []);
    },
    // The Watchlist: a ticker found, followed at a made-up price (M.quotes), in the plan with today's point.
    FinancesFollow: (sym) => {
      (M.followed ??= []).push(sym.symbol);
      const price = (M.quotes || {})[sym.symbol];
      if (!price) return later(null).then(() => { throw new Error(`Ghostfolio has no price for ${sym.symbol} right now: try again later, or another ticker`); });
      const day = M.finances.today;
      const w = { symbol: sym.symbol, name: sym.name, dataSource: sym.dataSource, currency: sym.currency, since: day, from: price, price, history: [{ date: day, amount: price }] };
      M.finances = { ...M.finances, plan: { ...M.finances.plan, watch: [...(M.finances.plan.watch || []), w] } };
      return later(M.finances);
    },
    FinancesAddInvestment: (x) => {
      if (M.investAddProblem) return later(null).then(() => { throw new Error(M.investAddProblem); });
      (M.investAdded ??= []).push(x);
      if (x.newName) M.finances = { ...M.finances, plan: { ...M.finances.plan, accounts: [...M.finances.plan.accounts, { id: x.newName.toLowerCase().replace(/[^a-z0-9]+/g, '-'), name: x.newName, kind: 'investment', balance: 0 }] } };
      return later({ view: M.finances, unmatched: [], accounts: 3, holdings: 9 });
    },
    // An open holding's buys and sales (investTrades, else one buy a holding from the example: its shares, at what was paid,
    // on the day it was first read); a change or a delete keeps what is left (in investChanged, investDeleted) and puts the
    // holding's shares and paid right from them, at its price; investTradeProblem: why Ghostfolio did not take it.
    FinancesInvestmentTrades: (account, symbol) => {
      M.investTrades ??= (M.finances.plan.accounts || []).flatMap((a) => (a.holdings || []).map((h) => ({ id: `${a.id}:${h.symbol}:1`, account: a.id, symbol: h.symbol, dataSource: 'YAHOO', currency: a.currency || 'USD', shares: h.shares, total: h.paid, date: h.history?.[0]?.date || '2025-01-02' })));
      return later(M.investTrades.filter((t) => t.account === account && t.symbol === symbol).sort((x, y) => (x.date < y.date ? 1 : -1)));
    },
    FinancesChangeInvestment: (t) => {
      if (M.investTradeProblem) return later(null).then(() => { throw new Error(M.investTradeProblem); });
      (M.investChanged ??= []).push(t);
      M.investTrades = M.investTrades.map((x) => (x.id === t.id ? { ...x, ...t } : x));
      return later(mockTradesRead(t.account, t.symbol));
    },
    FinancesDeleteInvestment: (account, id) => {
      if (M.investTradeProblem) return later(null).then(() => { throw new Error(M.investTradeProblem); });
      (M.investDeleted ??= []).push(id);
      const gone = M.investTrades.find((x) => x.id === id);
      M.investTrades = M.investTrades.filter((x) => x.id !== id);
      return later(mockTradesRead(account, gone?.symbol));
    },
    FinancesFromWallos: () => (M.wallosProblem ? later(null).then(() => { throw new Error(M.wallosProblem); }) : later(M.wallos || [])),
    // The calendar feed's link for the plan's key, over the tailnet; calendarProblem: no https address to give.
    FinancesCalendar: () => (M.calendarProblem ? later(null).then(() => { throw new Error(M.calendarProblem); })
      : later(M.finances?.plan?.calendarKey ? `https://homelab.tail1.ts.net:8099/finances.ics?key=${M.finances.plan.calendarKey}` : '')),
    // The iPhone's Apple Pay Shortcut: tapLink how it stands, each thing asked kept in tapped; tapProblem why it can't be on.
    FinancesTap: (what) => {
      (M.tapped ??= []).push(what);
      if (what === 'on' && M.tapProblem) return later(null).then(() => { throw new Error(M.tapProblem); });
      if (what) M.tapLink = what === 'on' ? { on: true, url: 'https://homelab.tail1.ts.net:8099/finances/add', key: String(M.tapped.length).repeat(48), heard: {} } : { on: false, heard: {} };
      return later(M.tapLink ? { ...M.tapLink } : { on: false, heard: {} });
    },
    // An export saved where the dialog said: exportPick, '' for cancelled; each kept in exported.
    ExportFinances: (name, text) => { (M.exported ??= []).push({ name, text }); return later(M.exportPick ?? `/Users/alex/Downloads/${name}`); },
    // A month to print: kept in M.printed; the app opens it in the browser.
    PrintFinances: (name, html) => { (M.printed ??= []).push({ name, html }); return later(`/Users/alex/Homelab/reports/finances/${name}`); },
    SaveFinancesLedger: (l) => {
      if (M.ledgerConflict) {
        const why = M.ledgerConflict;
        M.ledgerConflict = false;
        if (M.ledgerElsewhere) M.ledger = { ...M.ledger, transactions: [...M.ledger.transactions.filter((t) => t.id !== M.ledgerElsewhere.id), M.ledgerElsewhere] };
        return later(null).then(() => { throw new Error(typeof why === 'string' ? why : 'Finances were changed on another device after this was read. The latest is shown now: check your change and save it again'); });
      }
      // A new one's ID is its own (the engine's ledgerID), never one another has.
      const ids = new Set(l.transactions.map((t) => t.id));
      const newID = (i) => { let n = i + 1; while (ids.has('n' + n)) n++; ids.add('n' + n); return 'n' + n; };
      const transactions = l.transactions.map((t, i) => ({ ...t, id: t.id || newID(i) })).sort((a, b) => (a.date < b.date ? -1 : a.date > b.date ? 1 : 0));
      // What it says was paid (matchLedger's own rules are internal/finance's tests'): each link kept now pays its nearest day.
      if (M.finances?.dues) {
        const was = M.ledger?.transactions || [], linked = (list) => new Map(list.filter((t) => t.payment).map((t) => [t.id, t]));
        const before = linked(was), after = linked(transactions), days = (a, b) => Math.abs(new Date(a) - new Date(b)) / 864e5;
        const paid = (M.finances.paid || []).filter((p) => !before.has(p.transaction) || after.get(p.transaction)?.payment === p.payment);
        for (const t of after.values()) {
          if (before.get(t.id)?.payment === t.payment || paid.some((p) => p.transaction === t.id)) continue;
          const due = (M.finances.dues[t.payment] || []).filter((d) => days(d, t.date) <= 16 && !paid.some((p) => p.payment === t.payment && p.due === d)).sort((a, b) => days(a, t.date) - days(b, t.date))[0];
          if (due) paid.push({ payment: t.payment, due, date: t.date, amount: Math.abs(t.amount), planned: Math.abs(t.amount), transaction: t.id });
        }
        M.finances = { ...M.finances, paid };
      }
      (M.ledgerSaved ??= []).push(l); M.ledger = { rev: 'r' + (M.ledgerSaved.length + 1), transactions }; return later(M.ledger); },
    Storage: () => later(M.storage || { when: new Date(Date.now() - 5 * 3600e3).toISOString(), photos: [{ name: 'Anna Smith', email: 'anna@example.com', bytes: 412e9 }, { name: 'Ben Smith', email: 'ben@example.com', bytes: 168e9 }], apps: [{ app: 'paperless', bytes: 18.4e9 }, { app: 'navidrome', bytes: 2.1e9 }, { app: 'vaultwarden', bytes: 41e6 }], volumes: [{ app: 'immich-pgdata', bytes: 3.2e9 }, { app: 'immich-model-cache', bytes: 1.1e9 }, { app: 'moneymatter-db', bytes: 212e6 }] }),
    SettingTests: () => later(['ADGUARD_PASSWORD', 'ADGUARD_USER', 'BACKUP_DESTINATION', 'CLOUDFLARE_API_TOKEN', 'DUPLICATI_PASSWORD', 'HEARTBEAT_URL', 'MEDIA_ROOT', 'NPM_API_EMAIL', 'NPM_API_PASSWORD', 'NTFY_PHONE_PASSWORD', 'NTFY_PUBLISH_TOKEN', 'NTFY_READ_TOKEN', 'TUNNEL_TOKEN']),
    CopySetting: (key) => { (M.copiedSettings ||= []).push(key); return later(null); },
    CopyAppKey: (id) => { (M.copiedKeys ||= []).push(id); return later(null); },
    Kept: () => later({ ...(M.kept || {}) }),
    MarkKept: (key, on) => { M.kept = { ...(M.kept || {}), [key]: on }; if (!on) delete M.kept[key]; (M.markedKept ||= []).push([key, on]); if (M.unkeptApps && key.startsWith('app:')) M.unkeptApps[key.slice(4)] = on ? 0 : 1; return later(null); },
    Unkept: () => later({ ...(M.unkeptApps || {}) }),
    ChooseFolder: () => later(''),
    TestSetting: (key) => later(M.tests?.[key] || { key, ok: true, message: 'Accepted.' }, 300),
    // What Fix it would do (homelab fix --json): fixPlan, else nothing.
    FixPlan: () => later(M.fixPlan || { runtime: true, items: [] }),
    // What Update apps would update (homelab update --all --json): updatePlan, else the three apps cliLog's update-all
    // names: Navidrome with a newer release, Mealie with a newer image.
    UpdatePlan: () => later(M.updatePlan || { apps: [
      { id: 'navidrome', name: 'Navidrome', news: 'new', running: '0.53.3', newest: '0.54.0', releases: 1, page: 'https://github.com/navidrome/navidrome/releases' },
      { id: 'vikunja', name: 'Vikunja', news: 'current', running: 'v0.24.6' },
      { id: 'mealie', name: 'Mealie', news: '', image: 'ready' },
    ], held: [] }, 150),
    // One app's (homelab update <app> --check --json), from its page: appUpdatePlan by app, else its row above.
    async AppUpdatePlan(id) {
      const plan = await this.UpdatePlan();
      return { apps: M.appUpdatePlan?.[id] ? [M.appUpdatePlan[id]] : plan.apps.filter((a) => a.id === id), held: [] };
    },
    // What Remove old containers would remove (homelab cleanup --json): cleanupPlan, else Decypharr's old container. Once
    // run, cleanupAfter (none left by default); cleanupFails: the command fails and leaves them.
    // Move apps in's rows (homelab adopt --all --json): moveIn, none by default; its run says moveInSays.
    MoveInPlan: () => later(M.moveIn || { apps: [], others: [] }, 150),
    CleanupPlan: () => later(M.cleanupPlan || { containers: [{ name: 'decypharr', image: 'cy01/blackhole:latest', app: 'decypharr', appName: 'Decypharr' }] }, 150),
    // A token with "bad" in it is one Cloudflare refuses; any other is saved, and a renewal then goes through.
    SetCloudflareToken: async (token) => {
      (window.tokenSet ||= []).push(token);
      await later(null, 150);
      if (token.includes('bad')) throw 'Cloudflare didn’t take that token for your domain';
      if (M.homelabFails) delete M.homelabFails['domain-renew'];
    },
    async Homelab(action, target, apply) {
      (M.homelabRan ||= []).push(action);
      (M.homelabFor ||= []).push([action, target]);
      emit('cli:log', `$ homelab ${action}`);
      const steps = apply ? M.cliSteps?.[action] || [] : [];
      for (const [i, text] of steps.entries()) { await later(null, 80); emit('cli:step', { n: i + 1, total: steps.length, text }); }
      // homelabLost: the page out of touch with the job for that long (ms), as companion.js says it.
      if (apply && M.homelabLost) { emit('job:away', true); await later(null, M.homelabLost); emit('job:away', false); }
      // A preview says what the command would do (cliPreview, as the computer words it), the run what it did.
      for (const line of (!apply && M.cliPreview?.[action]) || M.cliLog[action] || ['Nothing to do.']) { await later(null, 80); emit('cli:log', line.replace('%s', target)); }
      if (apply && M.jobApps?.[action]) await this.playApps(M.jobApps[action]);
      // homelabSays: lines it prints one by one, homelabPace ms apart (a backup's progress).
      for (const line of (apply && M.homelabSays?.[action]) || []) { await later(null, M.homelabPace || 300); emit('cli:log', line); }
      // homelabDelay: a long command (ms more once applied), to hide it while it runs.
      if (apply && M.homelabDelay) await later(null, M.homelabDelay);
      // AdGuard Home's switch (homelab adguard relay on|off): the house answered from this computer, or, with
      // relayRefuses, the reason it couldn't take port 53.
      if (/^dns-relay-(on|off)$/.test(action) && M.homeDNS) {
        const on = action === 'dns-relay-on';
        M.homeDNS = { ...M.homeDNS, relayOn: on, engine: undefined, problem: undefined,
          lanAnswers: on && !M.relayRefuses, relayProblem: on && M.relayRefuses ? M.relayRefuses : undefined };
      }
      // AdGuard Home's page on a Mac: the apps' names on its own Tailscale (homelab adguard names tailnet).
      if (action === 'dns-names-tailnet' && M.homeDNS) M.homeDNS = { ...M.homeDNS, names: 'tailnet' };
      // Remove from an app's page: its container goes (missing on Status).
      // Fix it once run: what it would still do (fixPlanAfter), nothing by default.
      if (apply && action === 'movein') {
        for (const line of M.moveInSays || []) { await later(null, M.homelabPace || 150); emit('cli:log', line); }
        M.status = { ...M.status, apps: M.status.apps.map((a) => ((M.moveInSays || []).includes(`  ✓ ${a.name} moved in`) ? { ...a, state: 'running' } : a)) };
        if ((M.moveInSays || []).some((l) => l.includes('not moved'))) throw new Error('not moved');
      }
      if (apply && action === 'sso') M.status = { ...M.status, apps: M.status.apps.map((a) => (target.split(',').includes(a.id) ? { ...a, oneSignIn: 'on' } : a)) };
      if (apply && action === 'cleanup') {
        if (M.cleanupFails) throw new Error(M.cleanupFails);
        M.cleanupPlan = M.cleanupAfter || { containers: [] };
      }
      // homelabFails: a command that stops with that error. restoreSkip: the restore test had nothing to test yet.
      if (M.homelabFails?.[action]) {
        // As homelab restore-test does: a test that stops is on record as failed.
        if (action === 'restore-test') M.backups = { ...M.backups, restoreTest: { ...M.backups.restoreTest, history: [...(M.backups.restoreTest.history || []), { when: new Date().toISOString(), passed: false, summary: 'The test stopped: ' + M.homelabFails[action] }] } };
        throw new Error(M.homelabFails[action]);
      }
      if (/^player-(move|back)$/.test(action) && M.films) {
        M.films = M.films.map((f) => (f.path === target ? { ...f, own: action === 'player-move' } : f));
        M.links = { ...M.links, player: { ...M.links.player, links: M.films.filter((f) => f.own).length } };
      }
      if (action === 'restore-test' && M.restoreSkip) M.backups = { ...M.backups, restoreTest: { ...M.backups.restoreTest, lastSkipped: new Date().toISOString(), skipReason: M.restoreSkip } };
      if (apply && action === 'fix') M.fixPlan = M.fixPlanAfter || { runtime: true, items: [] };
      if (apply && action === 'remove') M.status = { ...M.status, apps: M.status.apps.map((a) => (a.id === target ? { ...a, state: 'missing', health: undefined, since: undefined } : a)) };
    },
    async WatchAddress(name, address) {
      (M.addressSet ||= []).push([name, address]);
      await later(null);
      if (M.addressError) throw new Error(M.addressError);
      const rest = (M.status.others || []).filter((o) => !o.address || o.name !== name), now = new Date().toISOString();
      M.status = { ...M.status, others: address ? [...rest, { name, address, state: 'running', watched: true, since: now, checked: now, ms: 12 }] : rest };
    },
    // What Uptime Kuma watches (M.kuma); kumaError: it can't be read.
    async UptimeKuma() {
      await later(null);
      if (M.kumaError) throw new Error(M.kumaError);
      return M.kuma || { found: [] };
    },
    // Homepage's bookmarks (M.bookmarks).
    async HomepageLinks() { await later(null); return M.bookmarks || { found: [] }; },
    async WatchAddresses(list) {
      M.addressesSet = [...(M.addressesSet || []), list];
      await later(null);
      const now = new Date().toISOString();
      M.status = { ...M.status, others: [...(M.status.others || []).filter((o) => !list.some((a) => o.address && a.name === o.name)),
        ...list.map(({ name, address, quiet, everyone }) => ({ name, address, everyone, state: 'running', ...(quiet ? {} : { watched: true, since: now, checked: now, ms: 12 }) }))] };
    },
    async WatchContainer(name, on) {
      (M.watchSet ||= []).push([name, on]);
      await later(null);
      if (M.watchError) throw new Error(M.watchError);
      M.status = { ...M.status, others: (M.status.others || []).map((o) => (o.name === name ? { ...o, watched: on || undefined } : o)).filter((o) => o.watched || o.state !== 'gone') };
    },
    // settingDelay: a slow change (ms); settingError: it fails with it.
    async SetAppSetting(id, setting, on) {
      (M.settingsSet ||= []).push([id, setting, on]);
      if (M.settingDelay) await later(null, M.settingDelay);
      if (M.settingError) throw new Error(M.settingError);
      if (setting === 'pinned') {
        const pinned = (M.status.pinned || []).filter((x) => x !== id).concat(on ? [id] : []);
        M.status = { ...M.status, pinned, apps: M.status.apps.map((a) => (a.id === id ? { ...a, pinned: on } : a)) };
        return;
      }
      if (setting === 'sleep') {
        M.status = { ...M.status, apps: M.status.apps.map((a) => (a.id === id ? { ...a, sleeps: on, ...(on || !a.asleep ? {} : { asleep: false, state: 'running' }) } : a)) };
        return;
      }
      if (setting === 'sundays') {
        M.status = { ...M.status, apps: M.status.apps.map((a) => (a.id === id ? { ...a, updateDays: on ? ['sun'] : undefined } : a)) };
        return;
      }
      if (setting === 'away') {
        M.status = { ...M.status, apps: M.status.apps.map((a) => (a.id === id ? { ...a, reach: on ? 'away' : 'home' } : a)) };
        return;
      }
      const key = setting === 'updates' ? 'held' : 'quiet';
      M.status = { ...M.status, apps: M.status.apps.map((a) => (a.id === id ? { ...a, [key]: !on } : a)) };
    },
    // runSteps: the steps a setup step's command reports (cli:step), as Docker's setup does.
    RunSetup: async (id) => {
      (M.ran ||= []).push(id);
      for (const s of M.runSteps?.[id] || []) { await later(null, 200); emit('cli:step', s); }
      // runFails: a step whose command fails, with the CLI's own last line.
      if (M.runFails?.[id]) { await later(null, 300); emit('setup:log', '✗ ' + M.runFails[id]); throw new Error(M.runFails[id]); }
      M.setup = M.setup.map((st) => (st.id === id && M.runMarksDone ? { ...st, state: 'done' } : st));
      return later(M.setup, M.runSteps?.[id] ? 800 : 600);
    },
    RunSetupChoice(id, i) { M.setup = M.setup.map((s) => (s.id === id ? { ...s, state: 'done', chosen: s.choices[i].label } : s)); return later(M.setup, 300); },
    // wireLinks: what the wiring reports, one link at a time.
    // FixQbitPassword: Connect apps' "Give qBittorrent the password in Settings"; the next Wire signs in.
    async FixQbitPassword() { M.qbitPasswordGiven = true; M.wireLinks = M.wireAfterQbitPassword || M.wireLinks; return later(null, 120); },
    async Wire() { for (const l of M.wireLinks || []) { await later(null, 80); emit('link', l); } return later(M.wireLinks || []); },
    // WireSeerr: Connect apps with Seerr's first sign-in; keeps the name only (never the password) to check.
    async WireSeerr(user, password) { M.seerrUser = user; M.seerrPasswordGiven = !!password; const links = M.wireAfterSignIn || M.wireLinks || []; for (const l of links) { await later(null, 80); emit('link', l); } return later(links); },
    Phones: () => later(M.phones || []),
    People: () => later(M.people || []),
    // Who keeps their Finances private, and when they last saved them (only that).
    PrivateFinances: () => later(M.privateFinances || {}),
    PersonAction: (action, name, email, apps) => {
      M.people ||= [];
      const end = (v) => (v === 'never' || !v ? undefined : /^\d+d$/.test(v) ? new Date(Date.now() + parseInt(v, 10) * 864e5).toISOString() : new Date(new Date(v + 'T00:00:00').getTime() + 864e5).toISOString());
      if (action === 'until') M.people = M.people.map((p) => (p.username === name ? { ...p, until: end(apps[0]) } : p));
      if (action === 'add') M.people.push({ username: name.split(' ')[0].toLowerCase(), name, email, apps: apps.filter((a) => !a.startsWith('until=')), until: end((apps.find((a) => a.startsWith('until=')) || '').slice(6)), added: new Date().toISOString(), removed: '0001-01-01T00:00:00Z' });
      if (action === 'remove') M.people = M.people.filter((p) => p.username !== name);
      if (action === 'apps' || action === 'share') M.people = M.people.map((p) => (p.username === name ? { ...p, [action === 'apps' ? 'apps' : 'shares']: apps } : p));
      M.personActions = [...(M.personActions || []), [action, name, email, apps]];
      emit('cli:log', `$ homelab person ${action} ${name}`);
      return later(null, 200);
    },
    QR: () => later(qrStandIn),
    OpenNativeApp: (id) => { M.openedNative = id; return later(null); },
    Background: () => later([
      { name: 'Start the apps after a restart', what: 'Waits for the container runtime and your drives, then starts the apps.', when: 'at login', label: 'com.homelab.startup', installed: true },
      { name: 'Nightly backup', what: 'Copies the databases and settings for the encrypted off-site backup.', when: 'daily at 03:30', label: 'com.homelab.backup', installed: true },
      { name: 'Menu bar icon', what: 'Shows how the homelab is doing and opens this app.', when: 'at login', label: 'tray', installed: false }]),
    Weekly: () => later(M.weekly || { title: 'Homelab this week: 1 thing to look at', body: '\u2713 22 apps running\n\u2713 Backups: 12 copies, all fresh\n\u2022 No restore test yet (Backups \u203a Test a restore)\n\u2713 3 attacks blocked', problems: 1 }),
    RestoreLeft: () => later(M.restoreLeft || { from: '', restored: false }),
    MoveLeft: () => later({ from: '', missing: [], notBack: M.moved && M.moved !== 'out' && !M.moveLeft ? M.moveNotBack || [] : [], ...M.moveLeft }),
    // The folder a stopped move or restore waits for, chosen (M.picks; '' cancelled): no longer missing then.
    MissingFolder: (key) => { const dir = M.picks?.[key] ?? '/Volumes/New'; if (dir) for (const l of [M.moveLeft, M.restoreLeft]) if (l?.missing) l.missing = l.missing.filter((f) => f.key !== key); (M.picked ||= []).push(key); return later(dir); },
    RestoreFolder: async () => { await later(null, 30); if (M.restorePick === null) throw new Error('No homelab backup in that folder. Choose the one your backups were saved to, on your backup drive or in your cloud drive.'); return { from: M.restorePick || '/Volumes/Backup/Homelab', restored: false }; },
    RestoreBackup: async (from, passphrase) => {
      (M.restores ||= []).push([from, passphrase]);
      emit('cli:log', `$ homelab rebuild ${from} --apply`);
      const steps = ['Opening your settings', 'Bringing back the databases', "Bringing back your apps' data", 'Starting your apps', 'Turning the nightly backups on again'];
      for (const [i, text] of steps.entries()) { emit('cli:step', { n: i + 1, total: steps.length, text }); await later(null, M.restoreSlow ?? 60); if (M.restoreStops?.[0]?.[0] === i) { const [, why, left] = M.restoreStops.shift(); M.restoreLeft = left; throw new Error(why); } }
      if (M.restoredStatus) M.status = M.restoredStatus;
      return M.notBack || [];
    },
    Move: async (direction) => { M.moved = direction; emit('cli:log', `$ homelab move ${direction}`); if (direction !== 'out' && M.moveStops) { M.moveLeft = M.moveStops; M.moveStops = null; await later(null, 100); throw new Error("the media drive (/Volumes/Old) isn't on this machine"); } if (direction !== 'out') M.moveLeft = null; for (const s of M.moveSteps || []) { emit('cli:step', s); await later(null, 150); } return later(M.moveFile ?? '/Users/you/homelab-move.tar', 200); },
    OpenWelcome: (u) => { M.opened = u; return later(null); },
    OpenSheet: (u) => { M.openedSheet = u; return later(null); },
    PairPhone: (name, canChange, finances) => { M.paired = { name, canChange, finances }; return later({ code: 'K7QX4MRA', links: M.pairLinks || ['https://homelab.example.com/#pair=K7QX4MRA', 'http://192.168.1.10:8099/#pair=K7QX4MRA'], qr: qrStandIn, wallQR: qrStandIn, off: false }); },
    // The money card a wall screen shows (M.wall), as homelab serve sends it: no amount while hidden.
    FinancesWall: () => later(M.wall || { payday: '2026-11-06', who: ['Alex'], left: 739.77, currency: 'USD', bills: [
      { name: 'Mortgage', institution: 'wellsfargo', date: '2026-11-01', amount: 1845 },
      { name: 'Netflix', institution: 'netflix', date: '2026-11-03', amount: 15.49 },
      { name: 'Internet', date: '2026-11-09', amount: 70 }] }),
    PairPerson: (username) => { M.pairedPerson = username; return later({ code: 'K7QX4MRA', links: M.pairLinks || ['https://homelab.example.com/#pair=K7QX4MRA'], qr: qrStandIn, wallQR: qrStandIn, off: false }); },
    SetPhonePerson(id, username) { const who = (M.people || []).find((p) => p.username === username); M.phones = M.phones.map((p) => (p.id === id ? { ...p, person: username || undefined, personName: who?.name, canChange: false } : p)); return later(M.phones); },
    SetPhoneFinances(id, level) { M.phones = M.phones.map((p) => (p.id === id ? { ...p, finances: level || undefined } : p)); return later(M.phones); },
    SetPhoneCanChange(id, on) { M.phones = M.phones.map((p) => (p.id === id ? { ...p, canChange: on } : p)); return later(M.phones); },
    SetPhoneUntil(id, hours) { M.phones = M.phones.map((p) => (p.id === id ? { ...p, until: hours ? new Date(Date.now() + hours * 36e5).toISOString() : undefined } : p)); return later(M.phones); },
    RemovePhone(id) { M.phones = M.phones.filter((p) => p.id !== id); return later(M.phones); },
    Report: () => later({ text: 'Homelab report\n', helper: '' }, 300),
    ReportLive: () => (M.reportError ? Promise.reject(new Error(M.reportError)) : later({ text: 'Homelab report\n', helper: '' }, 1500)),
    // Tidy Up (M.tidy): what the screen reads, and its jobs: each run is kept
    // in M.tidyRuns and plays M.tidyEvents["kind action"] as media:event.
    TidyUp: () => (M.tidyNever ? new Promise(() => {}) : later(M.tidy)),
    // Home's second column (M.lately): what runs, and the last day's news.
    Lately: () => { M.latelyAsked = (M.latelyAsked || 0) + 1; return later(M.lately || { running: { now: {} }, shrinking: [], done: [] }); },
    TidyReview: () => later(M.tidyReview || []),
    TidyCover: () => later(''),
    // A library's items (app/tidy.go's TidyItems): made-up albums (or films, books…), M.tidyItemCount of them (60 unless
    // set: the memory check sets 2,000), M.tidyItems[kind] when a smoke sets its own; found, sorted and paged as the Mac does.
    TidyItems: (kind, query, sortBy, offset, limit, only) => {
      if (M.tidyItemsError) return Promise.reject(new Error(M.tidyItemsError));
      const all = (M.tidyItems?.[kind] || (kind === 'movies' || kind === 'tv' ? tidyVideos(kind, M.tidyItemCount ?? 40) : kind === 'books' ? tidyBooks(M.tidyItemCount ?? 40) : kind === 'audiobooks' ? tidyAudiobooks(M.tidyItemCount ?? 40) : kind === 'comics' ? tidyComics(M.tidyItemCount ?? 40) : kind === 'games' ? tidyGames(M.tidyItemCount ?? 40) : kind === 'podcasts' ? tidyPodcasts(M.tidyItemCount ?? 12) : tidyMadeUp(kind, M.tidyItemCount ?? 60))).slice();
      const q = (query || '').toLowerCase().trim();
      // Missing: the shows the last TV scan listed (missing_list).
      const missing = new Set((M.tidy?.libraries?.find((l) => l.kind === kind)?.last?.scan?.result?.missing_list || []).map((g) => g.show));
      // Each one's genre, once its count kept them (each): the counted genres in turn; the last has none where some do.
      const gc = M.tidy?.libraries?.find((l) => l.kind === kind)?.last?.['genre-counts']?.result, names = gc?.each ? [...Object.keys(gc.genres || {}), ...(gc.unplaced ? [''] : [])] : [];
      const genreOf = new Map(all.map((it, i) => [it.id, names[i % names.length]]));
      const genres = names.map((name) => ({ name, count: all.filter((it) => genreOf.get(it.id) === name).length }));
      const is = (it, w) => (w.startsWith('genre:') ? genreOf.get(it.id) === w.slice(6) : w.startsWith('quality:') ? it.quality === w.slice(8) : w.startsWith('platform:') ? it.id.startsWith(w.slice(9) + '/') : w === 'missing' ? missing.has(it.title) : w === 'nocover' ? !it.cover
        : w === 'nolyrics' ? !!it.lyricsKnown && (it.lyrics || 0) < it.tracks : w === 'unreadable' ? !!it.unreadable : w === 'unwatched' ? kind === 'movies' && !!it.unwatched : it.shrink === w);
      const filters = (kind === 'games' ? [...new Set(all.map((it) => 'platform:' + it.id.split('/')[0]))].sort() : ['quality:4K', 'quality:1080p', 'quality:720p', 'quality:SD', 'nolyrics', 'nocover', 'unwatched', 'unreadable']).map((w) => ({ only: w, count: all.filter((it) => is(it, w)).length })).filter((f) => f.count && f.count < all.length);
      const match = all.filter((it) => (only || '').split('|').every((w) => !w || is(it, w)) && (!q || (it.title + ' ' + (it.sub || '')).toLowerCase().includes(q)));
      const desc = (sortBy || '').startsWith('-'), by = (sortBy || 'added').replace(/^-/, '');
      const key = (it) => (by === 'title' ? it.title.toLowerCase() : by === 'artist' ? (it.artist || it.sub || '').toLowerCase() : by === 'year' ? it.year || '' : by === 'size' ? it.size || 0 : -it.added);
      match.sort((a, b) => { const x = key(a), y = key(b); const c = x < y ? -1 : x > y ? 1 : a.id < b.id ? -1 : 1; return desc ? -c : c; });
      (M.tidyItemCalls ??= []).push([kind, query, sortBy, offset, limit, only || '']);
      return later({ kind, total: match.length, items: match.slice(offset, offset + limit), ...(names.length ? { genres } : {}), ...(filters.length ? { filters } : {}) }, M.tidyItemsDelay ?? 40); // a slow first read: M.tidyItemsDelay
    },
    // One item's page (M.tidyItem[id] when a smoke sets its own, or M.tidyItemError): its files as its kind keeps them.
    TidyItem: (kind, id) => {
      if (M.tidyItemError) return Promise.reject(new Error(M.tidyItemError));
      if (M.tidyItem?.[id]) return later(M.tidyItem[id]);
      const base = id.split('/').pop();
      const files = kind === 'music' ? Array.from({ length: 11 }, (_, i) => ({ name: `${String(i + 1).padStart(2, '0')} Track ${i + 1}.flac`, size: 31e6 + i * 1e6 }))
        : kind === 'tv' ? [1, 2].flatMap((s) => Array.from({ length: 6 }, (_, i) => ({ name: `Season 0${s}/${base} - S0${s}E0${i + 1}.mkv`, size: 1.4e9 })))
        : [{ name: `${base}.${kind === 'books' ? 'epub' : 'mkv'}`, size: kind === 'books' ? 2.1e6 : 18.4e9 }];
      const format = { music: 'FLAC', books: 'EPUB' }[kind] || 'MKV';
      return later({ id, title: base, added: 0, folder: `/Users/sam/Hobbies/${kind}/${id}`, files, size: files.reduce((t, f) => t + f.size, 0), format, art: window.__tidyCover(kind, id), cover: true, ...(kind === 'music' ? { lyrics: 9 } : {}), ...(kind === 'movies' ? { quality: '4K', minutes: 170, genre: 'Crime' } : {}),
        ...(kind === 'tv' ? { guide: [1, 2].map((s) => ({ number: s, size: s === 1 ? 8.4e9 : 0, episodes: ['Pilot', 'The Long Way Round', '', 'Halves', 'What Came After', 'Home'].map((title, i) => ({ number: i + 1, title, file: `Season 0${s}/${base}.S0${s}E0${i + 1}.1080p.WEB.h264-grp.${s === 1 ? 'mkv' : 'strm'}`, ...(s === 1 ? { size: 1.4e9 } : { stream: true }) })) })), quality: '1080p', genre: 'Drama', missing: [{ season: 1, episodes: [7, 8, 9, 12] }, { season: 0, episodes: [2] }] } : {}) });
    },
    // Tonight's picks: M.tidyTonight when a smoke sets its own ({ picks: [] }: nothing unwatched).
    TidyTonight: (minutes, mood, shown) => {
      if (M.tidyTonight) return later(M.tidyTonight);
      const all = [['movies', 'Paddington 2', '2017', 104, 'Family'], ['movies', 'Clue', '1985', 94, 'Funny'], ['tv', 'The Bear', '', 30, 'Drama'], ['movies', 'The Grand Budapest Hotel', '2014', 99, 'Funny'], ['movies', 'Prisoners', '2013', 153, 'Tense']]
        .filter(([kind, id, , long, genre]) => (!minutes || long <= minutes) && (!mood || genre === mood) && !shown.includes(`${kind}/${id}`));
      return later({ picks: all.slice(0, 3).map(([kind, title, year, long, genre]) => ({ kind, item: { id: title, title, year, added: 0, cover: true }, art: window.__tidyCover(kind, title), minutes: long, genre })), moods: ['Funny', 'Tense', 'Drama', 'Family'], more: all.length > 3 });
    },
    // Complete a set: none unless a smoke or a picture sets M.tidySets; each request is kept in M.tidyRequested (M.requestFails: refused).
    TidySets: () => later(M.tidySets ?? { sets: [], requests: true }),
    TidyGaps: () => (M.gapsFail ? Promise.reject(new Error("Audiobookshelf didn't answer")) : later(M.tidyGaps ?? { series: [], books: 0 })),
    TidyRequest: (id) => { if (M.requestFails) return Promise.reject(new Error(M.requestFails)); (M.tidyRequested ||= []).push(id); return later(null); },
    // Requests: M.requests is what the homelab has ({ rows, trouble }), M.requestHits what a search finds; M.requestFails refuses a change.
    // With M.requestDisk it is kept in this browser's storage, as the Mac keeps it on its disk: a page opened again reads it back.
    ...(() => {
      const disk = 'mock.requests';
      const now = () => { const k = M.requestDisk && localStorage.getItem(disk); return k ? JSON.parse(k) : { rows: [], ...(M.requests || {}) }; };
      const keep = (d) => { M.requests = d; if (M.requestDisk) localStorage.setItem(disk, JSON.stringify(d)); };
      const all = () => { const d = now(); return { ...d, version: String([...JSON.stringify(d)].reduce((a, c) => (a * 31 + c.charCodeAt(0)) | 0, 7)) }; };
      const change = (what, f) => { (M.requestCalls ||= []).push(what); if (M.requestFails) return Promise.reject(new Error(M.requestFails)); const d = now(); d.rows = f(d.rows); keep(d); return later(all()); };
      const not = (kind, id) => (r) => r.kind !== kind || r.id !== id;
      return {
        Requests: (since) => { (M.requestReads ||= []).push(since); const l = all(); return later(since === l.version ? { version: l.version, same: true, rows: [] } : l); },
        RequestsFind: (q) => { (M.requestSearches ||= []).push(q); return later({ hits: M.requestHits || [] }); },
        RequestsPoster: (name) => { (M.requestPosters ||= []).push(name); return later(window.__tidyCover('movies', name)); },
        RequestsAsk: (t) => change(['ask', t.kind, t.id], (rows) => (rows.some((r) => !not(t.kind, t.id)(r)) ? rows : [{ ...t, state: 'sending', asked: new Date().toISOString() }, ...rows])),
        RequestsRemove: (kind, id) => change(['remove', kind, id], (rows) => rows.filter(not(kind, id))),
        // M.requestTop is what the best are, for any picks (M.requestPicks keeps them).
        RequestsTop: (p) => { (M.requestPicks ||= []).push(p); return M.requestTopFails ? Promise.reject(new Error(M.requestTopFails)) : later({ hits: (M.requestTop || []).filter((h) => h.kind === p.kind).slice(0, p.top) }); },
        RequestsAddList: (name, titles) => { (M.requestCalls ||= []).push(['list', name, titles.map((t) => t.id)]); if (M.requestFails) return Promise.reject(new Error(M.requestFails)); const d = now();
          keep({ ...d, lists: [...(d.lists || []), { id: 'l' + ((d.lists || []).length + 1), name, kind: titles[0].kind, done: 0, of: titles.length, left: titles.length * 2 }] }); return later(all()); },
        RequestsLookMissing: (id) => { (M.requestCalls ||= []).push(['missing', id]); if (M.requestFails) return Promise.reject(new Error(M.requestFails)); const d = now();
          keep({ ...d, missing: d.missing.map((m) => (m.id === id ? { ...m, seasons: m.seasons.map((s) => (s.coming ? s : { ...s, look: true })) } : m)) }); return later(all()); },
        RequestsLookForAll: () => { (M.requestCalls ||= []).push(['every']); if (M.requestFails) return Promise.reject(new Error(M.requestFails)); const d = now(), of = d.missing.flatMap((m) => m.seasons).filter((s) => !s.coming).length;
          keep({ ...d, lists: [...(d.lists || []), { id: 'all', name: 'Missing episodes', kind: 'tv', look: true, done: 0, of, left: of * 2 }] }); return later(all()); },
        RequestsListDo: (id, what) => { (M.requestCalls ||= []).push([what, id]); if (M.requestFails) return Promise.reject(new Error(M.requestFails)); const d = now();
          keep({ ...d, lists: what === 'stop' ? d.lists.filter((b) => b.id !== id) : d.lists.map((b) => (b.id === id ? { ...b, paused: what === 'pause' } : b)) }); return later(all()); },
        RequestsLook: (kind, id) => change(['look', kind, id], (rows) => rows.map((r) => (not(kind, id)(r) ? r : { ...r, look: true }))),
      };
    })(),
    // Keep or let go: none unless a smoke or a picture sets M.tidyLetGo; each mark is kept in M.tidyMarks.
    TidyLetGo: () => { const g = M.tidyLetGo, marks = M.tidyMarks ||= {};
      if (!g) return later({ cards: [], left: 0, size: 0, going: [] });
      const at = (p) => `${p.kind}/${p.item.id}`, open = g.filter((p) => !marks[at(p)]);
      return later({ cards: open.slice(0, 12).map((p) => ({ ...p, art: window.__tidyCover(p.kind, p.item.id) })), left: open.length, size: open.reduce((n, p) => n + p.item.size, 0),
        going: g.filter((p) => marks[at(p)] === 'go').map((p) => ({ kind: p.kind, id: p.item.id, title: p.item.title, size: p.item.size })) }); },
    TidyDecide: (kind, id, choice) => { (M.tidyMarks ||= {})[`${kind}/${id}`] = choice; (M.tidyDecided ||= []).push([kind, id, choice]); return later(null); },
    // What was left partway: M.tidyCarry when a smoke or a picture sets some.
    TidyCarryOn: () => later(M.tidyCarry ?? []),
    // What came lately, for the front page's New row: M.tidyNew when a smoke sets its own ([]: nothing new).
    TidyNewest: () => later(M.tidyNew ?? [['movies', 'Dune: Part Two', '2024'], ['music', 'In Rainbows', 'Radiohead · 2007'], ['books', 'Project Hail Mary', 'Andy Weir'], ['tv', 'Severance', '2 seasons'], ['movies', 'Arrival', '2016'], ['music', 'Blonde', 'Frank Ocean · 2016'], ['books', 'Piranesi', 'Susanna Clarke'], ['movies', 'Heat', '1995'], ['music', 'Kind of Blue', 'Miles Davis · 1959'], ['tv', 'The Bear', '3 seasons'], ['books', 'Circe', 'Madeline Miller'], ['movies', 'Spirited Away', '2001']]
      .map(([kind, title, sub], i) => ({ kind, item: { id: `${title}`, title, sub, year: '', added: Math.floor(Date.now() / 1000) - i * 90000, cover: true }, art: window.__tidyCover(kind, title) }))),
    TidyItemCovers: (kind, ids) => { (M.tidyCoverCalls ??= []).push([kind, ids]); return later(Object.fromEntries(ids.map((id) => [id, window.__tidyCover(kind, id)]))); },
    // Send a book: who it can go to (M.tidyReaders, or M.noReaders: Calibre-Web not set up for it), each piece kept in M.sentPieces
    // (M.sendFails: the error the next ones answer), and where it is: M.bookStates in turn, then taken.
    TidyReaders: () => (M.noReaders ? Promise.reject(new Error("Calibre-Web isn't set up for this yet")) : later(M.tidyReaders || [{ name: 'Alex', ready: true }, { name: 'Jordan', ready: true }, { name: 'Pat', ready: false }])),
    TidySendBook: (id, name, to, at, size, piece) => {
      if (M.sendFails?.length) { const e = M.sendFails.shift(); if (e) return Promise.reject(new Error(e)); }
      const n = atob(piece).length;
      (M.sentPieces ??= []).push({ id, name, to, at, size, n });
      const whole = at + n >= size;
      return later({ state: whole ? 'waiting' : 'coming', name, file: whole ? `${to || '_library'}/${name}` : '', got: at + n, at: 1 }, M.sendDelay ?? 20);
    },
    TidyBookState: (file, since) => later({ state: M.bookStates?.length ? M.bookStates.shift() : 'taken', name: file.split('/').pop(), file, got: 0, at: since }),
    // Overview's covers: M.tidyArt[kind] when set, else three made-up covers in the library's shape (none for comics).
    TidyArtwork: (kind) => later(M.tidyArt?.[kind] ?? (kind === 'comics' ? [] : [0, 1, 2].map((i) => {
      const sq = kind === 'music' || kind === 'audiobooks', w = 200, h = sq ? 200 : kind === 'games' ? (i === 1 ? 140 : 266) : 300, hues = [12, 205, 140, 280, 45, 330];
      const c = hues[(i + kind.length) % hues.length];
      return 'data:image/svg+xml,' + encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="hsl(${c},70%,62%)"/><stop offset="1" stop-color="hsl(${c + 40},65%,32%)"/></linearGradient></defs><rect width="100%" height="100%" fill="url(#g)"/><circle cx="${w * 0.7}" cy="${h * 0.3}" r="${w * 0.18}" fill="rgba(255,255,255,.35)"/></svg>`);
    }))),
    TidyReveal: (path) => { M.revealed = path; return later(null); },
    // The Inbox card: what it keeps (M.tidyInbox, each call) and the folder picker's answer (M.pickFolder, '' for cancelled).
    TidySetInbox: (folders, when) => {
      (M.tidyInbox ??= []).push({ folders, when });
      M.tidy = { ...M.tidy, inbox: { ...M.tidy.inbox, folders, when } };
      return later(M.tidy);
    },
    // The Shrinking card's Gentle or Fast: what it keeps (M.tidyPace, each call).
    TidySetPace: (pace) => {
      (M.tidyPace ??= []).push(pace);
      M.tidy = { ...M.tidy, settings: { ...M.tidy.settings, TIDY_TDARR_PACE: pace } };
      return later(M.tidy);
    },
    // A Comic Vine key pasted on the Comics page: one with "bad" in it is refused (M.comicKeys, each call).
    TidyComicKey: (pasted) => {
      (M.comicKeys ??= []).push(pasted);
      if (pasted.includes('bad')) return Promise.reject("Comic Vine didn't accept this key: copy it again from comicvine.gamespot.com/api, signed in");
      M.tidy = { ...M.tidy, libraries: M.tidy.libraries.map((l) => (l.kind === 'comics' ? { ...l, comicVineKey: true } : l)) };
      return later(M.tidy);
    },
    // Hide and Show: what it keeps (M.tidyHidden, each call), each section's hidden flag set from it.
    TidySetHidden: (sections) => {
      (M.tidyHidden ??= []).push(sections);
      M.tidy = { ...M.tidy, settings: { ...M.tidy.settings, TIDY_HIDDEN: sections.join(',') }, libraries: M.tidy.libraries.map((l) => ({ ...l, hidden: sections.includes(l.kind) })),
        ...(M.tidy.games ? { games: { ...M.tidy.games, hidden: sections.includes('games') } } : {}),
        ...(M.tidy.podcastsFolder ? { podcastsFolder: { ...M.tidy.podcastsFolder, hidden: sections.includes('podcasts') } } : {}) };
      return later(M.tidy);
    },
    TidyPickFolder: () => later(M.pickFolder ?? ''),
    // Where should your libraries live?: M.tidyDrives, M.tidyPlaces[root] (else each library new there), what was kept
    // (M.mediaRoots, each call), and the folder picker's answer (M.pickMediaFolder).
    // Name these songs' Look it up: M.tidyAlbums (what MusicBrainz found), or M.tidyAlbumsFail (why it couldn't ask).
    TidyFindAlbums: (artist, album) => (M.tidyAlbumsFail ? Promise.reject(new Error(M.tidyAlbumsFail)) : later(M.tidyAlbums || [], 80)),
    // It's a film…'s and It's an episode…'s Look it up: M.tidyTitles.movie or .show, or M.tidyTitlesFail (why it couldn't ask).
    TidyFindTitles: (kind, name) => (M.tidyTitlesFail ? Promise.reject(new Error(M.tidyTitlesFail)) : later(M.tidyTitles?.[kind] || [], 80)),
    TidyDrives: () => later(M.tidyDrives || []),
    TidyPlace: (root) => later(M.tidyPlaces?.[root] || { root, libraries: ['music', 'books', 'movies', 'tv', 'audiobooks'].map((kind) => ({ kind, folder: root + '/' + (kind === 'books' ? 'Books' : kind), found: false, items: 0 })) }),
    TidySetMediaRoot: (root) => {
      (M.mediaRoots ??= []).push(root);
      M.tidy = { ...M.tidy, mediaRoot: root };
      return later(M.tidy);
    },
    TidyPickMediaFolder: () => later(M.pickMediaFolder ?? ''),
    // The groups folded on Status, kept by the computer for every device: M.statusFolds, and what was saved.
    StatusFolds: () => later(M.statusFolds || {}),
    // Send to my phone: the paired phones a page can go to (no wall screen), and each send kept to look at.
    SendTargets: () => later(M.sendTargets ?? [{ id: 'p1', name: "Sam's iPhone", finances: true }, { id: 'p2', name: 'The iPad' }, { id: 'p3', name: "Anna's iPhone", member: true, apps: ['immich-server'] }]),
    // The Collection's pictures: a card's own photo kept by its name (as the computer names it), and read back.
    SaveFinancesCardPicture: (dataURL) => { const name = 'ab'.repeat(16) + '.jpg'; (M.cardPictures ??= {})[name] = dataURL; return later(name); },
    FinancesCardPicture: (name) => later(M.cardPictures?.[name] || ''),
    // Update prices: what a read from TCGdex did (made up), and each card's prices over time.
    FinancesUpdatePrices: () => later(M.pricesRead ?? { updated: 3, kept: 1, notFound: ['Leaf Lizard'], unclear: ['Volt Mouse'] }),
    FinancesCardPrices: () => later(M.cardPrices ?? { 'ember-fox': [{ date: '2026-09-01', amount: 120 }, { date: '2026-10-01', amount: 150 }, { date: '2026-10-29', amount: 182.4 }] }),
    SendToPhone: (device, link, title) => { (M.sent ??= []).push({ device, link, title }); return later(null); },
    SetStatusFolds: (open) => { M.statusFolds = open; (M.statusFoldsSaved ??= []).push(open); return later(null); },
    TidyFixRows: (part) => { (M.fixRowsAsked ??= []).push(part); return M.fixRowsFail ? Promise.reject(new Error('x')) : later((M.fixRows || {})[part] || []); },
    TidyStopFix: () => { M.fixStopped = true; return later(null); },
    TidyStop: () => { M.tidyStopped = true; return later(null); },
    // What waits to be organized (app/tidydrop.go): M.staged; Choose files… adds M.chosen; × takes one off.
    TidyStaged: () => later(M.staged || []),
    // Add BIOS files…: M.biosPick, false for a picker cancelled.
    TidyChooseBios: (zip) => { (M.biosAsked ??= []).push(zip); return later(M.biosPick !== false); },
    // Connect RomM: M.rommSays, how long its yes takes (M.rommWait), or M.rommNo, why it didn't.
    TidyConnectRomm: () => { M.rommAsked = (M.rommAsked || 0) + 1; return new Promise((ok, no) => setTimeout(() => (M.rommNo ? no(new Error(M.rommNo)) : ok({ ...M.tidy, games: { ...M.tidy.games, romm: 'on' } })), M.rommWait ?? 50)); },
    TidyChooseFiles: () => { M.staged = [...(M.staged || []), ...(M.chosen || [])]; return later(M.staged); },
    TidyUnstage: (id) => { M.staged = (M.staged || []).filter((f) => id && f.id !== id); return later(M.staged); },
    // A job this window didn't start: M.tidyLocks plays what each ask finds (its step and bar); one with no lock ends it.
    TidyLock: () => {
      // M.tidyLockFails: how many asks fail first (a busy disk, say), then they answer.
      if (M.tidyLockFails > 0) { M.tidyLockFails--; return Promise.reject(new Error('open data/homelab.media.lock: resource busy')); }
      const r = M.tidyLocks?.length ? M.tidyLocks.shift() : (M.tidy?.lock ? { lock: M.tidy.lock, now: {} } : { now: {} });
      if (!r.lock && M.tidy) M.tidy = { ...M.tidy, lock: undefined };
      return later(r);
    },
    // Stop on a job this window didn't start: kept in M.tidyStoppedElsewhere; it ends after M.tidyStopSlow ms.
    TidyStopElsewhere: (pid, start) => {
      M.tidyStoppedElsewhere = [pid, start];
      setTimeout(() => { if (M.tidy) M.tidy = { ...M.tidy, lock: undefined }; }, M.tidyStopSlow || 0);
      return later(null);
    },
    // M.tidyStopSlow: the engine takes that many ms to reach a safe point after Stop.
    ...(M.tidyStopSlow ? { TidyStop: () => { setTimeout(() => { M.tidyStopped = true; }, M.tidyStopSlow); return later(null); } } : {}),
    // M.tidyUpFails, M.tidyReviewFails: how many reads fail first (then they answer), and M.tidyFailWhy what they say.
    ...(M.tidyUpFails ? { TidyUp: () => (M.tidyUpFails-- > 0 ? Promise.reject(new Error(M.tidyFailWhy || 'open data/media.json: permission denied')) : later(M.tidy)) } : {}),
    ...(M.tidyReviewFails ? { TidyReview: () => (M.tidyReviewFails-- > 0 ? Promise.reject(new Error(M.tidyFailWhy || "Calibre's database is locked")) : later(M.tidyReview || [])) } : {}),
    async TidyRun(kind, action, args, yes) {
      (M.tidyRuns ??= []).push([kind, action, args, yes]);
      for (const ev of M.tidyEvents?.[`${kind} ${action}`] || [{ type: 'ok', text: 'Done' }, { type: 'result', action, ok: true }]) { await later(null, 60); emit('media:event', ev); }
      if (M.tidyFails?.[`${kind} ${action}`]) throw new Error(M.tidyFails[`${kind} ${action}`]);
      // M.tidyAfter: what a job changes once it's done (Install: ffmpeg found, the scan that wanted it no longer fails).
      if (M.tidyAfter?.[`${kind} ${action}`]) Object.assign(M, M.tidyAfter[`${kind} ${action}`]);
      // M.tidyHold: a job still running (until TidyStop).
      if (M.tidyHold) await new Promise((r) => { const t = setInterval(() => { if (M.tidyStopped) { clearInterval(t); r(); } }, 50); });
      // M.tidyStopThrows: a stopped job ends as the computer's does, with its error (app/tidy.go).
      if (M.tidyStopThrows && M.tidyStopped) throw new Error('stopped: it picks up where it left off next time');
      // Organize: what it filed no longer waits (app/tidy.go tells the window).
      if (kind === 'inbox' && action === 'organize') { M.staged = (M.staged || []).filter((f) => !args.includes(f.id)); emit('tidy:staged', M.staged); }
      return later(null);
    },
    // Your own app: in the catalog from then on (M.added, by ID).
    AddCustom(spec) {
      (M.added ??= []).push(spec.id);
      M.catalog = { ...M.catalog, apps: [...M.catalog.apps, { id: spec.id, name: spec.name, category: spec.category, description: spec.description || spec.name, kind: 'optional', tier: 'experimental', public: false }] };
      return later(M.catalog);
    },
    // A stack you made: kept in the catalog's presets as yours (its ID from its name, as internal/stacks Slug makes it).
    SaveStack(s, was) {
      (M.saved ??= []).push([s, was]);
      const id = s.name.trim().toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');
      if (!s.name.trim()) return Promise.reject(new Error('give the stack a name'));
      if (!s.apps?.length) return Promise.reject(new Error('tick an app or two'));
      if (M.catalog.apps.some((a) => a.id === id) || M.catalog.presets.some((p) => p.id === id && (!p.own || p.id !== was))) return Promise.reject(new Error(`${s.name.trim()} is already an app or a set: pick another name`));
      const p = { id, name: s.name.trim(), description: s.description || undefined, token: '@' + id, apps: s.apps, own: true };
      const at = M.catalog.presets.findIndex((x) => x.own && x.id === was);
      M.catalog = { ...M.catalog, presets: at >= 0 ? M.catalog.presets.map((x, i) => (i === at ? p : x)) : [...M.catalog.presets, p] };
      return later(M.catalog);
    },
    // A pasted compose file: M.pasted, else one app named after the first service.
    ReadCompose(text) {
      if (M.pasted) return later(M.pasted);
      const name = (/services:\s*\n\s+([a-z0-9-]+):/.exec(text) || [])[1];
      if (!name) return Promise.reject(new Error('no services: in it'));
      return later({ apps: [{ id: name, name: name[0].toUpperCase() + name.slice(1), image: 'example/' + name, port: 80, category: 'cloud', description: '', volumes: [], env: {} }], left: [] });
    },
    RemoveStack(id) {
      M.catalog = { ...M.catalog, presets: M.catalog.presets.filter((p) => !(p.own && p.id === id)) };
      return later(M.catalog);
    },
  } } };
  // Every call the page makes, by method (M.calls), for the checks that
  // count what a click asks the backend.
  const app = window.go.main.App;
  // StatusBoard as the app answers it: Status, with each card asked for
  // as a status:card event once its read is in (the cards' own mocks,
  // not counted as calls); the ones from files alongside Status, the rest
  // once it is read, and the pages' answers while it still checks them.
  // M.cardDelay holds a card back so many milliseconds more.
  const own = { ...app };
  const cardOf = { machine: 'Machine', watchdog: 'Watchdog', crash: 'LastCrash', savings: 'SavingsHistory', storage: 'Storage', alerts: 'Alerts', usage: 'Usage', week: 'Weekly', protection: 'Protection', downloads: 'Downloads', answers: 'Answers' };
  const files = ['watchdog', 'crash', 'savings', 'storage'];
  app.StatusBoard = (n, want) => {
    const card = (name) => later(null, M.cardDelay?.[name] || 0).then(() => own[cardOf[name]]()).then(
      (data) => emit('status:card', { board: n, name, data }),
      (e) => emit('status:card', { board: n, name, data: null, error: String((e && e.message) || e) }));
    want.filter((w) => files.includes(w)).forEach(card);
    return own.Status().then((st) => {
      want.filter((w) => !files.includes(w)).forEach(card);
      if (st.checking) card('answers');
      return st;
    });
  };
  // A paired phone (shoot.mjs's phone shots): the page is marked before any
  // script runs, as homelab serve marks it (companion.Page), and a method
  // the companion does not serve (phoneMethods in serve_phone*.go, or M.phoneMethods
  // for an older one) is refused as it refuses it (M.refused lists them).
  // Open stays the phone's own: companion.js opens the link itself.
  if (M.phoneMethods) {
    // The form as a phone gets it (serve_phone.go's listPhoneSettings): every setting, and the ones it may not change.
    const desk = app.Settings, deskSave = app.SaveSettings;
    // PhoneEveryday, as TestThePreviewsPhoneSettings keeps it: all but these stay the computer's.
    const everyday = ['TZ', 'SHOW_LIBRARY', 'SHOW_FINANCES', 'KEEP_AWAKE', 'BATTERY_SAVER', 'DESKTOP_ALERTS', 'READY_ALERTS', 'QUIET_HOURS', 'WATCHTOWER_SCHEDULE', 'UPDATE_COPY_LIMIT', 'AUTO_ROLLBACK', 'AUTO_HEAL',
      'UPDATES_HELD', 'OLLAMA_MODEL', 'SPEEDTEST_SCHEDULE', 'TIDY_UP', 'TIDY_INBOX', 'TIDY_INBOX_WHEN', 'TIDY_SCRUB', 'TIDY_TDARR_REST', 'TIDY_ARR_REST',
      'TIDY_KEEP_LANGUAGES', 'TIDY_VIDEO_CODEC', 'TIDY_SHRINK_LOSSLESS', 'TIDY_LYRICS', 'TIDY_MUSIC_ENGINE', 'PAPERLESS_OCR_LANGUAGE', 'PROTONVPN_SERVER_COUNTRIES'];
    const phoneForm = (list) => ({ settings: list, computerOnly: (list || []).filter((x) => x.secret || !everyday.includes(x.key)).map((x) => x.key) });
    app.Settings = () => desk().then(phoneForm);
    // Host as PhoneHost has it: the machine alone, its disks asked for by themselves.
    app.Host = () => later(Object.fromEntries(['os', 'machine', 'runtime', 'scheduler', 'supported', 'rootOK', 'runtimeOK', 'version'].map((k) => [k, M.host[k]])));
    app.Disks = () => later(M.host.disks);
    app.SaveSettings = (values) => deskSave(values).then(phoneForm);
    // Marked as companion.Page marks it: the web page, and the system of the computer it shows, whatever it's opened on.
    const mark = () => { const h = document.documentElement; h.classList.add(...M.phone); h.dataset.hostOs = M.host.os.startsWith('macOS') ? 'darwin' : M.host.os.startsWith('Windows') ? 'windows' : 'linux'; };
    if (document.documentElement) mark();
    else new MutationObserver((_, o) => { if (document.documentElement) { o.disconnect(); mark(); } }).observe(document, { childList: true });
    M.refused = [];
    // /api/me, as companion.js reads it: what the computer leaves to someone at it (companion.Computer); a member's phone adds hers below.
    window.phoneMe = Promise.resolve({ canChange: M.phone.includes('can-change'), computer: { hostOnly: M.hostOnly || [], hostOnlyJobs: M.hostOnlyJobs || [] } });
    for (const name of Object.keys(app)) {
      // The stand-in's own helpers (lower case, as playApps) are no method of the computer's: never refused.
      if (name === 'Open' || M.phoneMethods.includes(name) || /^[a-z]/.test(name)) continue;
      app[name] = () => { M.refused.push(name); return Promise.reject(Object.assign(new Error('not on the phone: use Homelab Wizard on the computer'), { name: 'NotOnPhone' })); };
    }
  }
  // A household member's phone (M.person, her username): whose phone it is,
  // as companion.js reads it, and her private Finances as the computer keeps
  // them (serve_phone_finances.go's sealed methods): M.sealed is the envelope it can't open,
  // M.sealedRev its rev; once sealed, the plain Finances calls are refused.
  // M.sealedConflict: the next sealed save is refused as if another of her
  // devices had saved first. The projection stands in for finance.wasm (the
  // example household's view, with her plan in it). M.passkey: Face ID's
  // passkey stands in, giving the same secret each time ('noprf': a passkey
  // that gives none, so a passphrase instead).
  // Plain Finances on a phone away from home (M.unreachable); M.answerLost: the next ledger is kept, its answer lost on the way;
  // M.refusePayee: home won't keep a ledger naming it. As with a member's below, mock.next is the page opened again.
  if (!M.person) {
    try { const next = sessionStorage.getItem('mock.next'); if (next) { Object.assign(M, JSON.parse(next)); sessionStorage.removeItem('mock.next'); } } catch { /* none */ }
    const gone = () => later(null).then(() => { throw Object.assign(new Error("The homelab can't be reached from here: at home, or with Tailscale on, it can."), { name: 'Away' }); });
    for (const name of ['Finances', 'SaveFinances', 'FinancesLedger', 'SaveFinancesLedger', 'FinancesShared']) {
      const there = app[name];
      app[name] = async (...args) => {
        if (M.unreachable) return gone();
        if (name === 'SaveFinancesLedger' && M.refusePayee && args[0].transactions.some((t) => t.payee === M.refusePayee)) throw new Error(`${M.refusePayee}: no account "gone"`);
        const r = await there(...args);
        if (name === 'SaveFinancesLedger' && M.answerLost) { M.answerLost = false; M.unreachable = true; return gone(); }
        return r;
      };
    }
  }
  if (M.person) {
    window.phoneMe = Promise.resolve({ person: M.person, personName: 'Anna', finances: M.phoneFinances || 'edit', computer: { hostOnly: M.hostOnly || [], hostOnlyJobs: M.hostOnlyJobs || [] } });
    // Her own Homelab (serve_phone_mine.go): M.mine is how she keeps it, M.stuck the apps she may restart, M.lockFirst while her
    // Finances aren't locked yet; the Library's kinds are M.mineKinds.
    document.documentElement ? document.documentElement.classList.add('member') : new MutationObserver((_, o) => { if (document.documentElement) { o.disconnect(); document.documentElement.classList.add('member'); } }).observe(document, { childList: true });
    M.mine ??= {};
    // Only their apps come to their phone (OnlyTheirs): M.mineApps.
    if (M.mineApps && M.status) M.status = { ...M.status, apps: M.mineApps.map((id) => (M.mineAsleep || []).includes(id) ? { ...M.status.apps.find((x) => x.id === id), id, name: M.catalog?.apps?.find((x) => x.id === id)?.name || id, url: 'http://localhost:1/' + id, address: id + '.example.test', state: 'stopped', health: '', asleep: true } : M.status.apps.find((x) => x.id === id) || { id, name: M.catalog?.apps?.find((x) => x.id === id)?.name || id, state: 'running', health: 'healthy', url: 'http://homelab.local:8080' }) };
    const items = app.TidyItems, item = app.TidyItem, newest = app.TidyNewest;
    app.MyHome = () => (M.mineError ? later(null).then(() => { throw new Error(M.mineError); }) : later({ name: 'Anna', home: { ...M.mine }, restart: M.stuck || [], links: M.myLinks, ...(M.lockFirst && !M.sealed ? { lockFirst: true } : {}) }));
    app.SaveMyHome = (home) => later(null).then(() => { if (M.saveMineError) throw new Error(M.saveMineError); (M.mineSaved ??= []).push(home); M.mine = home; return null; });
    app.RestartMine = (id) => later(null, 300).then(() => { (M.restarted ??= []).push(id); if (M.restartError) throw new Error(M.restartError); M.stuck = (M.stuck || []).filter((x) => x !== id); M.status = { ...M.status, apps: M.status.apps.map((a) => (a.id === id && a.asleep ? { ...a, asleep: false, state: 'running', health: 'healthy' } : a)) }; return null; });
    const lib = (fn) => (...args) => (M.libraryError ? later(null).then(() => { throw new Error(M.libraryError); }) : fn(...args));
    app.MyLibrary = lib(() => later({ kinds: M.mineKinds || ['movies', 'tv', 'music', 'audiobooks', 'books'] }));
    app.MyNewest = lib(() => newest());
    app.MyItems = lib((kind, find, order, offset, limit) => items(kind, find, order, offset, limit, ''));
    app.MyItem = lib((kind, id) => item(kind, id));
    app.MyCovers = lib((kind, ids) => later(Object.fromEntries(ids.map((id) => [id, window.__tidyCover(kind, id)]))));
    // M.away: the computer doesn't answer (as companion.js says it: an Away error); M.meAway, nor does /api/me.
    // sessionStorage's mock.next is what a case sets for the page opened again (its reload), as the phone would be.
    try { const next = sessionStorage.getItem('mock.next'); if (next) { Object.assign(M, JSON.parse(next)); sessionStorage.removeItem('mock.next'); } } catch { /* none */ }
    if (M.meAway) window.phoneMe = Promise.resolve({});
    const away = () => later(null).then(() => { throw Object.assign(new Error("The homelab can't be reached from here: at home, or with Tailscale on, it can."), { name: 'Away' }); });
    window.homelabFinance = { project: (plan) => ({ view: JSON.stringify({ ...(M.finances || {}), plan: JSON.parse(plan) }) }) };
    const sealedRev = () => (M.sealedRev ??= 'sealed-1');
    app.FinancesSealed = () => later(M.sealed ? { ...M.sealed, rev: sealedRev() } : null);
    app.SaveFinancesSealed = (rev, e) => {
      if (M.sealedConflict) { M.sealedConflict = false; M.sealedRev = 'sealed-elsewhere'; }
      if (M.sealed ? rev !== sealedRev() : rev !== 'new') return later(null).then(() => { throw new Error('Finances were changed on another device after this was read. The latest is shown now: check your change and save it again'); });
      if (rev === 'new') M.plainRemoved = true;
      M.sealed = e;
      M.sealedRev = 'sealed-' + ((M.sealedSaves = (M.sealedSaves || 0) + 1) + 1);
      return later({ rev: M.sealedRev });
    };
    app.FinancesSealedReceipt = (name) => (M.sealedReceipts?.[name] ? later(M.sealedReceipts[name]) : later(null).then(() => { throw new Error('no such receipt'); }));
    app.SaveFinancesSealedReceipt = (sealed) => { const name = `${String(Object.keys(M.sealedReceipts ??= {}).length).padStart(32, '0')}.sealed`; M.sealedReceipts[name] = sealed; return later(name); };
    for (const name of ['Finances', 'SaveFinances', 'FinancesLedger', 'SaveFinancesLedger', 'FinancesReceipt', 'SaveFinancesReceipt', 'FinancesWall']) {
      const plain = app[name];
      app[name] = (...args) => (M.sealed ? later(null).then(() => { throw new Error('your Finances are private: they open on your own phone, with Face ID or your recovery code, not from the computer'); }) : plain(...args));
    }
    // What the household shares with her (M.shared, as memberShared), and privacy turned off: refused for a stale
    // rev, or a ledger naming a sealed receipt (as the computer's SaveLedger refuses one); M.unsealed is what came.
    app.FinancesShared = () => later(M.shared || { currency: 'USD', shares: [] });
    app.UnsealFinances = (rev, plan, ledger) => {
      if (!M.sealed || rev !== sealedRev()) return later(null).then(() => { throw new Error('Finances were changed on another device after this was read. The latest is shown now: check your change and save it again'); });
      const bad = (ledger.transactions || []).find((t) => t.receipt && !/^[0-9a-f]{32}\.(jpg|png|webp|pdf)$/.test(t.receipt));
      if (bad) return later(null).then(() => { throw new Error(`${bad.date}: no receipt "${bad.receipt}"`); });
      M.unsealed = { plan, ledger };
      M.sealed = null;
      M.sealedReceipts = {};
      M.finances = { ...M.finances, plan };
      M.ledger = { rev: 'l-plain', transactions: ledger.transactions || [] };
      return later(true);
    };
    for (const name of ['FinancesSealed', 'SaveFinancesSealed', 'FinancesSealedReceipt', 'SaveFinancesSealedReceipt', 'UnsealFinances', 'FinancesShared', 'Finances', 'FinancesLedger']) {
      const there = app[name];
      app[name] = (...args) => (M.away ? away() : there(...args));
    }
    if (M.passkey) {
      const secret = new Uint8Array(32).fill(7);
      const answer = () => ({ rawId: new Uint8Array([1, 2, 3, 4]).buffer, getClientExtensionResults: () => ({ prf: M.passkey === 'noprf' ? { enabled: false } : { enabled: true, results: { first: secret.slice().buffer } } }) });
      Object.defineProperty(navigator, 'credentials', { value: { create: async () => { M.passkeyMade = (M.passkeyMade || 0) + 1; return answer(); }, get: async () => { M.passkeyAsked = (M.passkeyAsked || 0) + 1; return answer(); } } });
    }
  }
  // The mirror (app/mirror.go): Open a homelab's finds (M.mirrorFound, after M.mirrorFindMs) and its pairing
  // (M.pairError refuses the code); with M.mirror ({ host, os }) the page is marked as companion.MirrorPage marks it,
  // and every call goes to this stand-in as the host (MirrorCall). M.mirrorCalls lists what reached the host,
  // M.mirrorLocal what this computer did itself; M.onTheMirror and M.hostOnly are companion's lists (shoot.mjs).
  {
    const host = { ...app };
    app.MirrorState = () => later({ connected: !!M.mirror, host: M.mirror?.host || '', via: M.mirror?.via || '', reachable: !!M.mirror,
      onTheMirror: M.onTheMirror || [], hostOnly: M.hostOnly || [], hostOnlyJobs: M.hostOnlyJobs || [] });
    app.MirrorFind = () => later(M.mirrorFound || [], M.mirrorFindMs ?? 300);
    app.MirrorPair = (url, code, via) => {
      M.paired = { url, code, via };
      return later(null, 200).then(() => { if (M.pairError) throw new Error(M.pairError); return { connected: true, host: 'Mac mini', via, reachable: true, onTheMirror: [], hostOnly: [] }; });
    };
    app.MirrorForget = () => { M.forgot = true; return later(null); };
    app.MirrorCall = (method, args) => {
      (M.mirrorCalls ??= []).push(method);
      const fn = host[method];
      return fn ? fn(...(args || [])) : later(null).then(() => { throw new Error('[NotOnPhone] not on the phone: use Homelab Wizard on the computer'); });
    };
    for (const name of M.mirror ? M.onTheMirror || [] : []) {
      const own = app[name];
      if (own && !name.startsWith('Mirror')) app[name] = (...args) => { (M.mirrorLocal ??= []).push(name); return own(...args); };
    }
    if (M.mirror) {
      const mark = () => { const h = document.documentElement; h.classList.add('mirror'); h.dataset.host = M.mirror.host; h.dataset.hostOs = M.mirror.os || 'darwin'; };
      if (document.documentElement) mark();
      else new MutationObserver((_, o) => { if (document.documentElement) { o.disconnect(); mark(); } }).observe(document, { childList: true });
      setTimeout(() => emit('mirror:state', { connected: true, host: M.mirror.host, via: 'wifi', reachable: M.mirror.reachable ?? true, onTheMirror: [], hostOnly: [] }), 300);
    }
  }
  M.calls = {};
  for (const [name, fn] of Object.entries(app)) {
    if (typeof fn === 'function' && /^[A-Z]/.test(name)) app[name] = function (...args) { M.calls[name] = (M.calls[name] || 0) + 1; return fn.apply(this, args); };
  }
  // jobLeft: a job this tab began before it was loaded anew (companion.js), its action; jobGone: ended long ago.
  if (M.jobLeft) {
    if (M.begun) sessionStorage.setItem('homelab.backup.row', JSON.stringify(M.begun));
    window.homelabJob = {
      left: () => ({ action: M.jobLeft, at: Date.now() - 60000 }),
      async again() {
        await later(null, 100);
        if (M.jobGone) throw Object.assign(new Error('The homelab restarted before this was done'), { name: 'Gone' });
        const steps = M.cliSteps?.[M.jobLeft] || [];
        for (const [i, text] of steps.entries()) { await later(null, 80); emit('cli:step', { n: i + 1, total: steps.length, text }); }
        await later(null, M.homelabDelay || 0);
      },
    };
  }
})();
