// A one-time code for a phone, as a sheet shows it: the picture to scan, and the link for a phone that can't.
export function PairCode({ p, who }: { p: app.PhonePairing; who: string }) {
  const use = p.links?.[0] || '';
  return (
    <div class="paircode">
      {p.qr && <img src={p.qr} alt={`QR code for ${who}’s phone`} width={168} height={168} />}
      <ol>
        <li>Scan it with {who}’s camera</li>
        <li>Tap <strong>Pair</strong></li>
        <li>Share › <strong>Add to Home Screen</strong></li>
      </ol>
      <p class="muted">Works once, for 10 minutes · code <code>{p.code}</code></p>
      {!use.startsWith('https:') && <p class="warn" id="personOnlyLooks">Only over the home Wi-Fi: no Finances, no Library. Set up a domain or Tailscale first.</p>}
      {p.off && <p class="bad">The phone companion is off: Settings › Access.</p>}
      {use && <details><summary>Can’t scan it?</summary><p class="muted">Open this link on the phone: <code>{use}</code></p></details>}
    </div>
  );
}
