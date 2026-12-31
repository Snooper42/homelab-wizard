// Home's smokes: AdGuard Home's page and the devices' DNS.
// Each is { name, screen, mock?, phone?, run }: shoot.mjs opens the screen with the mock and runs it, in light and dark.
import { hoursAgo } from '../fixtures/base.mjs';
import { dnsOnMac, dnsReached, dnsUnreached, watchdog } from '../fixtures/home.mjs';
import { dnsShot } from '../fixtures/steps.mjs';

const adsSet = (page) => page.evaluate(() => (window.__MOCK.adsSet || []).join());
const adsHas = async (page, state, buttons) => {
  await page.waitForSelector(`#appAds .adsstate:text-is("${state}")`, { timeout: 5000 });
  const got = (await page.locator('#appAds button').allTextContents()).join('|');
  if (got !== buttons) throw new Error(`${state} offers ${got}`);
};
const threePauses = '5 min|30 min|1 hour';

export const homeDnsSmokes = [
  // Ad blocking (Lead, Dec 31): a pause always ends by itself, says when, and can be ended now; nothing pops up.
  { name: "AdGuard Home's page: Pause ad blocking says when it's back, and Turn back on now ends it", screen: 'app:adguard-home', mock: { homeDNS: dnsReached }, run: async (page) => {
    await adsHas(page, 'On', threePauses);
    for (const [words, minutes] of [['5 minutes', 5], ['30 minutes', 30], ['1 hour', 60]]) {
      await page.click(`#appAds button[aria-label="Pause ad blocking for ${words}"]`);
      await adsHas(page, 'Paused', 'Turn back on now');
      const back = await page.evaluate(() => new Date(window.__MOCK.ads.until).toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' }));
      if (!(await page.textContent('#appAds')).includes(`Back at ${back}`)) throw new Error(`${minutes}: ${await page.textContent('#appAds')}`);
      await page.click('#appAds button:text-is("Turn back on now")');
      await adsHas(page, 'On', threePauses);
      if (/Back at/.test(await page.textContent('#appAds'))) throw new Error('still says when it is back');
    }
    if ((await adsSet(page)) !== '5,0,30,0,60,0') throw new Error('asked for ' + (await adsSet(page)));
    if (await page.locator('dialog[open], [role=dialog]:visible').count()) throw new Error('a pop-up');
  } },
  { name: "AdGuard Home's page: a pause that ends is seen without a press", screen: 'app:adguard-home', mock: { homeDNS: dnsReached }, run: async (page) => {
    await adsHas(page, 'On', threePauses);
    await page.evaluate(() => { const go = window.go.main.App, was = go.PauseAdBlocking; go.PauseAdBlocking = (m) => was(m).then(() => (window.__MOCK.ads = { on: false, until: new Date(Date.now() + 1000).toISOString() })); });
    await page.click('#appAds button:text-is("5 min")');
    await adsHas(page, 'Paused', 'Turn back on now');
    await adsHas(page, 'On', threePauses);
  } },
  // A timer past 24.8 days fires at once: an end that far away, set elsewhere, must not have the page ask without stopping.
  { name: "AdGuard Home's page: a pause that ends weeks from now isn't asked about over and over", screen: 'app:adguard-home', mock: { homeDNS: dnsReached }, run: async (page) => {
    await adsHas(page, 'On', threePauses);
    // Each answer's end is a second on, as one counted from what is left can be.
    await page.evaluate(() => {
      const go = window.go.main.App, end = Date.now() + 40 * 86400000;
      let asked = 0;
      const far = () => Promise.resolve({ on: false, until: new Date(end + 1000 * asked).toISOString() });
      go.AdBlocking = () => { window.__MOCK.farAsked = ++asked; return far(); };
      go.PauseAdBlocking = far;
    });
    await page.click('#appAds button:text-is("5 min")');
    await adsHas(page, 'Paused', 'Turn back on now');
    await page.waitForTimeout(1500);
    const asked = await page.evaluate(() => window.__MOCK.farAsked || 0);
    if (asked > 2) throw new Error(`asked ${asked} times in a moment`);
  } },
  { name: "AdGuard Home's page: ad blocking off in AdGuard Home offers only Turn on", screen: 'app:adguard-home', mock: { homeDNS: dnsReached, ads: { on: false } }, run: async (page) => {
    await adsHas(page, 'Off', 'Turn on');
    await page.click('#appAds button:text-is("Turn on")');
    await adsHas(page, 'On', threePauses);
    if ((await adsSet(page)) !== '0') throw new Error('asked for ' + (await adsSet(page)));
  } },
  { name: "AdGuard Home's page: no answer and a refused sign-in are said, with no pause to press", screen: 'app:adguard-home', mock: { homeDNS: dnsReached, ads: { on: false, problem: 'silent' } }, run: async (page) => {
    await page.waitForSelector('#appAds :text("AdGuard Home isn\'t answering")', { timeout: 5000 });
    if ((await page.locator('#appAds .adsstate').count())) throw new Error('a state nobody could read');
    await page.evaluate(() => { window.__MOCK.ads = { on: false, problem: 'signin' }; });
    await page.click('#appAds button:text-is("Try again")');
    await page.waitForSelector('#appAds :text("AdGuard Home refused the sign-in")', { timeout: 5000 });
    if ((await page.locator('#appAds button').allTextContents()).join() !== 'Settings') throw new Error('it offers ' + (await page.locator('#appAds button').allTextContents()).join());
    if (await adsSet(page)) throw new Error('something was changed');
  } },
  { name: "AdGuard Home's page: a pause AdGuard Home doesn't take is said on the card, still on", screen: 'app:adguard-home', mock: { homeDNS: dnsReached, adsFail: "AdGuard Home didn't take the change" }, run: async (page) => {
    await page.click('#appAds button:text-is("5 min")', { timeout: 5000 });
    await page.waitForSelector('#appAds .adswrong:text-is("AdGuard Home didn\'t take the change")', { timeout: 5000 });
    await adsHas(page, 'On', threePauses);
  } },
  { name: "AdGuard Home's page on the web page: a pause from a device that may make changes", screen: 'app:adguard-home', phone: ['companion', 'can-change'], mock: { homeDNS: dnsReached }, run: async (page) => {
    await adsHas(page, 'On', threePauses);
    await page.click('#appAds button:text-is("30 min")');
    await adsHas(page, 'Paused', 'Turn back on now');
  } },
  { name: "AdGuard Home's page on the web page: a device that only looks sees the state and no button", screen: 'app:adguard-home', phone: ['companion'], mock: { homeDNS: dnsReached }, run: async (page) => {
    await adsHas(page, 'On', '');
    if (!(await page.textContent('#appAds')).includes('Blocking ads')) throw new Error(await page.textContent('#appAds'));
  } },
  // The relay as a switch (the owner, Dec 1, from the mockups): Answer the house from this Mac turns it on, says
  // Turning on…, and the card shows the address once the house reaches it; no Terminal.
  { name: "AdGuard Home's page: Answer the house turns the relay on, and the address answers", screen: 'app:adguard-home', mock: { homeDNS: dnsUnreached }, run: async (page) => {
    const sw = '#appDNS input.switch[aria-label="Answer the house from this Mac"]';
    await page.click(sw, { timeout: 5000 });
    await page.waitForSelector('#appDNS .dnsstate.warn:text-is("Turning on…")', { timeout: 3000 });
    await dnsShot(page, 'relay-turning-on');
    await page.waitForSelector('#appDNS .dnsip:text-is("10.0.0.30")', { timeout: 8000 });
    if ((await page.textContent('#appDNS .dnsstate')) !== 'Answering') throw new Error('its state: ' + (await page.textContent('#appDNS .dnsstate')));
    if (!(await page.isChecked(sw))) throw new Error('the switch is off, answering');
    if (!(await page.evaluate(() => window.__MOCK.homelabRan || [])).includes('dns-relay-on')) throw new Error('relay on never ran');
    await dnsShot(page, 'relay-answering');
  } },
  // The web page (the owner, Dec 24): the address, and how to set each device up, where it matters most: on the device.
  { name: "AdGuard Home's page on the web page: the address and Set up your devices, no switch", screen: 'app:adguard-home', phone: ['companion', 'can-change'], mock: { homeDNS: dnsReached }, run: async (page) => {
    await page.waitForSelector('#appDNS .dnsip', { timeout: 5000 });
    await page.click('#appDNS button:text-is("Set up your devices…")');
    await page.waitForSelector('#appDNS .dnssteps li.now', { timeout: 3000 });
    if (await page.locator('#appDNS input.switch').count()) throw new Error('the relay is switched at the computer only');
  } },
  { name: "AdGuard Home's page on the web page: what the server won't say there is left out, not guessed", screen: 'app:adguard-home', phone: ['companion', 'can-change'], run: async (page) => {
    await page.waitForSelector('#app .pagehead', { timeout: 5000 });
    await page.waitForTimeout(500);
    if (await page.locator('#appDNS').count()) throw new Error(await page.textContent('#appDNS'));
  } },
  // macOS refusing the port: why, in its words, Try again, and still no address to copy.
  { name: "AdGuard Home's page: a port the relay can't take is said, with Try again", screen: 'app:adguard-home', mock: { homeDNS: dnsUnreached, relayRefuses: "the relay couldn't take port 53 at 10.0.0.30: listen udp 10.0.0.30:53: bind: permission denied" }, run: async (page) => {
    await page.click('#appDNS input.switch[aria-label="Answer the house from this Mac"]', { timeout: 5000 });
    await page.waitForSelector('#appDNS li:has-text("didn\'t let the relay answer on port 53") button:text-is("Try again")', { timeout: 8000 });
    const text = await page.textContent('#appDNS');
    // The owner, Dec 1: macOS refused it, and Allow never helped; the way round it is said, the raw reason on hover.
    if (!text.includes('Use Tailscale below instead') || text.includes('Allow')) throw new Error('the way round it: ' + text);
    if (!(await page.locator('#appDNS [title*="permission denied"]').count())) throw new Error('the reason is not on hover: ' + text);
    if (text.includes('permission denied')) throw new Error('the raw reason is on the card: ' + text);
    if ((await page.locator('#appDNS .dnsip, #appDNS .dnsaddr button:text-is("Copy")').count()) !== 0) throw new Error('an address offered that does not answer');
    if (/homelab /.test(text)) throw new Error('a command on the page: ' + text);
    await dnsShot(page, 'relay-refused');
  } },
  // Off puts it back: the switch goes off and the house is told to stay on Automatic.
  { name: "AdGuard Home's page: switching the relay off puts it back", screen: 'app:adguard-home', mock: { homeDNS: { ...dnsUnreached, lanAnswers: true, relayOn: true, engine: undefined, problem: undefined } }, run: async (page) => {
    const sw = '#appDNS input.switch[aria-label="Answer the house from this Mac"]';
    await page.waitForSelector('#appDNS .dnsip:text-is("10.0.0.30")', { timeout: 5000 });
    await page.uncheck(sw);
    await page.waitForSelector('#appDNS .dnsstate.bad:text-is("Not reachable")', { timeout: 8000 });
    if (await page.isChecked(sw)) throw new Error('the switch stayed on');
    if (!(await page.evaluate(() => window.__MOCK.homelabRan || [])).includes('dns-relay-off')) throw new Error('relay off never ran');
  } },
  // Home's DNS banner: the one button that fixes it (the relay), and AdGuard Home's page.
  { name: "Home's DNS banner: Answer the house opens AdGuard Home's page with the relay turning on", screen: 'status', mock: { homeDNS: dnsUnreached, watchdog: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0.3), problem: dnsUnreached.problem + '. Keep your devices\' DNS on Automatic for now. Or have this Mac answer the house itself: homelab adguard relay on.' }] } }, run: async (page) => {
    await page.waitForSelector('#statusDNS button:text-is("Open AdGuard Home")', { timeout: 8000 });
    await page.click('#statusDNS button:text-is("Answer the house from this Mac")');
    await page.waitForSelector('#app h1:has-text("AdGuard Home")', { timeout: 5000 });
    await page.waitForSelector('#appDNS .dnsip:text-is("10.0.0.30")', { timeout: 10000 });
    if (!(await page.evaluate(() => window.__MOCK.homelabRan || [])).includes('dns-relay-on')) throw new Error('relay on never ran');
  } },
  { name: "Home's DNS banner: no buttons on the phone", screen: 'status', phone: ['companion'], mock: { homeDNS: dnsUnreached, watchdog: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0.3), problem: dnsUnreached.problem + ". Keep your devices' DNS on Automatic for now. Or have this Mac answer the house itself: homelab adguard relay on. Or reach it through Tailscale: homelab install tailnet-dns." }] } }, run: async (page) => {
    await page.waitForSelector('#statusDNS', { timeout: 8000 });
    if (await page.locator('#statusDNS button').count()) throw new Error('a relay button on the phone');
    // No button can fix it from here, so it says where the fix is, with no command to type.
    const words = await page.innerText('#statusDNS');
    if (!words.includes('Fix it on the Mac, on AdGuard Home’s page.') || !words.includes('on Automatic for now.') || /homelab [a-z]/.test(words)) throw new Error('its words: ' + words);
  } },
  // AdGuard Home's page says which address to give the devices (the owner, Nov 30: "make it easy for me to locate the
  // DNS that I have to configure manually on every device"): large, with Copy, and how to set it on each device.
  { name: "AdGuard Home's page: the address to give the devices, to copy, and how to set it", screen: 'app:adguard-home', mock: { homeDNS: dnsReached }, run: async (page) => {
    await page.waitForSelector('#appDNS .dnsip:text-is("192.168.1.10")', { timeout: 5000 });
    if ((await page.textContent('#appDNS .dnsstate')).trim() !== 'Answering') throw new Error('its state: ' + (await page.textContent('#appDNS .dnsstate')));
    await page.click('#appDNS .dnsaddr button:text-is("Copy")');
    await page.waitForSelector('#appDNS .dnsaddr button:has-text("Copied")', { timeout: 3000 });
    // The owner, Dec 1, "way less words": Set up your devices… walks the router and each device (its own test
    // below); the list beside it, and "Set it as your router's DNS server", went.
    await page.waitForSelector('#appDNS button:text-is("Set up your devices…")', { timeout: 3000 });
    if (await page.locator('#appDNS .dnshow, #appDNS :text("Set it as your router")').count()) throw new Error('the per-device list is still beside Set up your devices…');
    await dnsShot(page, 'answering');
    // No Tailscale route yet: the way to set it up, which opens its page to add.
    await page.click('#appDNS button:text-is("Set it up")');
    await page.waitForSelector('#status[data-part="add"] #storeHead h1:text-is("Ad blocking on the tailnet")', { timeout: 5000 });
  } },
  // The owner's house, Nov 30: AdGuard Home answered on the Mac and nothing on the home network reached it. The page
  // says so, offers no address that doesn't answer, says to leave the devices on Automatic, and names OrbStack's switch.
  // The setup walkthrough (the owner's mockup, Dec 1): four steps in the card, and step 4 sees a real device's lookup.
  { name: "AdGuard Home's page: the setup walks four steps and sees a device look something up", screen: 'app:adguard-home', mock: { homeDNS: { ...dnsReached, relayOn: true } }, run: async (page) => {
    await page.click('#appDNS button:text-is("Set up your devices…")');
    // The walkthrough takes the card's place: the address block and the switches are gone while it is open.
    if (await page.locator('#appDNS .dnsip').count()) throw new Error('the address block is still under the walkthrough');
    if (await page.locator('#appDNS input.switch').count()) throw new Error('the switches are still under the walkthrough');
    const now = async () => (await page.locator('#appDNS .dnssteps li.now').innerText()).replace(/\s+/g, ' ');
    if (!/Answer the house from this Mac.*192\.168\.1\.10 answers\./.test(await now())) throw new Error('step 1: ' + await now());
    await dnsShot(page, 'setup-1');
    await page.click('#appDNS .dnsnav button:text-is("Next")');
    const two = await now();
    for (const want of ['Point your devices at 192.168.1.10', '192.168.1.1', 'Configure DNS', 'DNS server assignment'])
      if (!two.includes(want)) throw new Error(`step 2 lacks ${want}: ${two}`);
    await dnsShot(page, 'setup-2');
    await page.click('#appDNS .dnsnav button:text-is("Next")');
    if (!/Keep this Mac's address.*reserve 192\.168\.1\.10/.test(await now())) throw new Error('step 3: ' + await now());
    // Back goes back a step, and the done step shows its tick.
    await page.click('#appDNS .dnsnav button:text-is("Back")');
    if (!(await now()).startsWith('2')) throw new Error('Back: ' + await now());
    await page.click('#appDNS .dnsnav button:text-is("Next")');
    await page.click('#appDNS .dnsnav button:text-is("Next")');
    if (!/Waiting for its lookup/.test(await now())) throw new Error('step 4 waits: ' + await now());
    // A phone looks something up: the relay notes its address, and step 4 sees it on its next read.
    await page.evaluate(() => { window.__MOCK.homeDNS = { ...window.__MOCK.homeDNS, lastDevice: '192.168.1.42', lastDeviceAt: new Date().toISOString() }; });
    await page.waitForSelector('#appDNS .dnssteps li.now:has-text("192.168.1.42 looked something up just now")', { timeout: 8000 });
    await dnsShot(page, 'setup-4');
    await page.click('#appDNS .dnsnav button:text-is("Done")');
    if (await page.locator('#appDNS .dnssteps').count()) throw new Error('Done left the walkthrough open');
    await page.waitForSelector('#appDNS .dnsip', { timeout: 3000 });
  } },
  { name: "AdGuard Home's page: an old lookup doesn't pass step 4", screen: 'app:adguard-home', mock: { homeDNS: { ...dnsReached, relayOn: true, lastDevice: '192.168.1.42', lastDeviceAt: hoursAgo(3) } }, run: async (page) => {
    await page.click('#appDNS button:text-is("Set up your devices…")');
    for (let i = 0; i < 3; i++) await page.click('#appDNS .dnsnav button:text-is("Next")');
    const text = await page.locator('#appDNS .dnssteps li.now').innerText();
    if (/looked something up/.test(text) || !/Waiting/.test(text)) throw new Error('a 3-hour-old lookup passed: ' + text);
  } },
  { name: "AdGuard Home's page: no setup while the house can't reach it", screen: 'app:adguard-home', mock: { homeDNS: dnsUnreached }, run: async (page) => {
    await page.waitForSelector('#appDNS .dnsstate.bad', { timeout: 5000 });
    if (await page.locator('#appDNS button:text-is("Set up your devices…")').count()) throw new Error('a setup for an address nothing reaches');
  } },
  { name: "AdGuard Home's page: an address the house can't reach is never offered", screen: 'app:adguard-home', mock: { homeDNS: dnsUnreached }, run: async (page) => {
    await page.waitForSelector('#appDNS .dnsstate.bad:text-is("Not reachable")', { timeout: 5000 });
    const text = await page.textContent('#appDNS');
    for (const w of ["can't reach it at 10.0.0.30", 'Automatic']) if (!text.includes(w)) throw new Error(`no "${w}": ${text}`);
    // This computer can answer the house itself: the relay's switch, off, in place of OrbStack's tip (Dec 1).
    if (!(await page.locator('#appDNS input.switch[aria-label="Answer the house from this Mac"]:not(:checked)').count())) throw new Error('no relay switch: ' + text);
    if ((await page.locator('#appDNS .dnsip, #appDNS .dnshow, #appDNS button:text-is("Copy")').count()) !== 0) throw new Error('an address offered that does not answer');
    if (/homelab |tailnet-dns/.test(text)) throw new Error('a command on the page: ' + text);
    await dnsShot(page, 'not-reachable');
  } },
  // A Mac (ISSUE-0029: macOS keeps port 53 at its address for administrators): the relay is never offered; Use
  // Tailscale moves the apps' names to the Mac's own Tailscale, the why on hover.
  { name: "AdGuard Home's page on a Mac: Use Tailscale in the relay's place", screen: 'app:adguard-home', mock: { homeDNS: dnsOnMac }, run: async (page) => {
    await page.waitForSelector('#appDNS li:has-text("Apps\' names on Tailscale") button:text-is("Use Tailscale")', { timeout: 5000 });
    if (await page.locator('#appDNS input.switch, #appDNS :text("Answer the house")').count()) throw new Error('the relay offered on a Mac');
    const text = await page.innerText('#appDNS');
    if (/homelab |administrator/.test(text)) throw new Error('a command or the why on the card: ' + text);
    // One way round it: not a second Tailscale row (the homelab's own container) under it.
    if (await page.locator('#appDNS :text("Away from home too")').count()) throw new Error('two Tailscale offers: ' + text);
    if (await page.locator('#appDNS :text("Local Network")').count()) throw new Error("OrbStack's tip beside Use Tailscale: " + text);
    await dnsShot(page, 'mac-use-tailscale');
    await page.click('#appDNS button:text-is("Use Tailscale")');
    await page.waitForSelector('#appDNS button:text-is("Use Tailscale")', { state: 'detached', timeout: 8000 });
    if (!(await page.evaluate(() => window.__MOCK.homelabRan || [])).includes('dns-names-tailnet')) throw new Error('names tailnet never ran');
    if (!(await page.locator('#appDNS li:has-text("Apps\' names on Tailscale")').count())) throw new Error('the row went once done');
    await dnsShot(page, 'mac-names-on-tailscale');
  } },
  { name: "Home's DNS banner on a Mac: no Answer the house, only AdGuard Home's page", screen: 'status', mock: { homeDNS: dnsOnMac, watchdog: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0.3), problem: dnsOnMac.problem }] } }, run: async (page) => {
    await page.waitForSelector('#statusDNS button:text-is("Open AdGuard Home")', { timeout: 8000 });
    if (await page.locator('#statusDNS button:has-text("Answer the house")').count()) throw new Error('the relay offered on a Mac');
    const words = await page.innerText('#statusDNS');
    if (/homelab |relay/.test(words) || !words.includes("Or reach it through your Mac's own Tailscale.")) throw new Error('the banner: ' + words);
  } },
  // With ad blocking on the tailnet: the Tailscale address to copy, and no Set it up.
  { name: "AdGuard Home's page: the Tailscale address, with ad blocking on the tailnet", screen: 'app:adguard-home', mock: { homeDNS: { ...dnsUnreached, engine: undefined, problem: undefined, tailnet: '100.64.0.7' } }, run: async (page) => {
    await page.waitForSelector('#appDNS li:has-text("Tailscale 100.64.0.7") button:text-is("Copy")', { timeout: 5000 });
    // The owner, Dec 1, "way less words": the admin console's path is gone from the row.
    if (await page.locator('#appDNS :text("Set it in Tailscale")').count()) throw new Error('the Tailscale row still says where to set it');
    if (await page.locator('#appDNS button:text-is("Set it up")').count()) throw new Error('Set it up, with it set up');
    if ((await page.textContent('#appDNS .dnsstate.ok')) !== 'Through Tailscale') throw new Error('the household has DNS through Tailscale, and the card says otherwise');
    if (await page.locator('#appDNS :text("Local Network")').count()) throw new Error("OrbStack's switch named on another engine");
    await dnsShot(page, 'tailscale');
  } },
  // Only AdGuard Home's page has it, and only on this computer.
  { name: "Your devices' DNS is on AdGuard Home's page only", screen: 'app:vikunja', mock: { homeDNS: dnsReached }, run: async (page) => {
    await page.waitForSelector('#app h1:has-text("Vikunja")', { timeout: 5000 });
    await page.waitForTimeout(300);
    if (await page.locator('#appDNS').count()) throw new Error("on Vikunja's page");
  } },
  // A phone that may only look has the address since Dec 24 (docs/Parity.md), and nothing that changes the computer.
  { name: "Your devices' DNS on a phone that may only look: the address, nothing to switch", screen: 'app:adguard-home', phone: ['companion'], mock: { homeDNS: dnsReached }, run: async (page) => {
    await page.waitForSelector('#app h1:has-text("AdGuard Home")', { timeout: 5000 });
    await page.waitForTimeout(300);
    await page.waitForSelector('#appDNS .dnsip', { timeout: 5000 });
    if (await page.locator('#appDNS input').count()) throw new Error('a switch on a phone');
  } },
  // The owner's Mac, Nov 29: every device's DNS went dead when the router gave the Mac a new address, while every check
  // passed. The watchdog's words lead Home: what changed, strong, then how to fix it for good; the line elsewhere names it.
  { name: "Home: the devices' DNS lost leads the page, with what changed and the fix", screen: 'status', mock: { statusOpen: '',
    watchdog: { ...watchdog, failing: [{ name: 'home dns', since: hoursAgo(0.3), problem: "Your Mac's network address changed from 192.168.1.10 to 192.168.1.23, so devices using AdGuard (192.168.1.10) lost DNS. Fix it for good: in your router, reserve 192.168.1.10 for this Mac (a DHCP reservation, sometimes called a static lease), then renew the Mac's lease (System Settings › Network › Details › TCP/IP › Renew DHCP Lease). Every device works again without being touched. Or point the devices (or the router's DNS setting) at 192.168.1.23, then run homelab adguard accept." }] } }, run: async (page) => {
    const banner = page.locator('#statusDNS');
    await banner.waitFor({ timeout: 5000 });
    const top = await page.$$eval('#tiles > .card', (cs) => cs.map((c) => c.id));
    if (top[0] !== 'statusDNS') throw new Error('the DNS banner is not first: ' + top.join(', '));
    const strong = await banner.locator('strong').textContent();
    if (strong !== "Your Mac's network address changed from 192.168.1.10 to 192.168.1.23, so devices using AdGuard (192.168.1.10) lost DNS.") throw new Error('the headline: ' + strong);
    if (!/^Fix it for good: in your router, reserve 192\.168\.1\.10/.test(await banner.locator('.muted').textContent())) throw new Error('no fix under it');
    const [b, apps] = await Promise.all([banner.boundingBox(), page.locator('#statusApps').boundingBox()]);
    if (b.y + b.height > apps.y || b.width < apps.width * 2) throw new Error('the banner is not across the top');
  } },
];
