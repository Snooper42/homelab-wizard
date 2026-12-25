
export interface Walkthrough {
  /** What's needed first, before the steps can work. */
  lead: string;
  steps: string[];
  /** The page the first step opens, and its button's words. */
  link?: { url: string; label: string };
}

export const walkthroughs: Record<string, Walkthrough> = {
  // Proton's manual port-forwarding page: a P2P server, NAT-PMP on. Gluetun
  // picks the server itself, so any P2P one does: only the key is kept.
  PROTONVPN_WIREGUARD_PRIVATE_KEY: {
    lead: 'Needed for downloads through the VPN, and only on a paid Proton VPN plan: the free plan doesn’t allow downloads like these.',
    steps: [
      'Sign in at account.protonvpn.com and click Downloads in the menu on the left. Scroll down past the apps to WireGuard configuration.',
      'Fill in its parts 1 to 3: any name (homelab, say), Router as the platform, and under VPN options turn on NAT-PMP (Port Forwarding). Leave the other options as they are.',
      'In part 4, Select a server to connect to, press Create next to any server marked P2P (⇄).',
      'A window shows the new file. Copy only the long text after PrivateKey = (it ends with =) and paste it here. Leave the rest.',
    ],
    link: { url: 'https://account.protonvpn.com/downloads', label: 'Open Proton’s WireGuard page' },
  },
  TORBOX_API_KEY: {
    lead: 'Needed for Decypharr, on a paid TorBox plan.',
    steps: [
      'Sign in at torbox.app and open Settings.',
      'Under API Key, press Copy and paste the key here.',
    ],
    link: { url: 'https://torbox.app/settings', label: 'Open TorBox settings' },
  },
  HARDCOVER_API_KEY: {
    lead: 'Needed for SeerrNG, to find books and their covers. The account is free.',
    steps: [
      'Sign in at hardcover.app, or make an account.',
      'Open Account settings, then Hardcover API.',
      'Copy the key and paste it here.',
    ],
    link: { url: 'https://hardcover.app/account/api', label: 'Open Hardcover’s key page' },
  },
  COMICVINE_API_KEY: {
    lead: 'Needed for Kapowarr, to find comics and their issues. The account is free.',
    steps: [
      'Sign in at comicvine.gamespot.com, or make an account.',
      'Open the page below: your key is on it.',
      'Copy the key and paste it here.',
    ],
    link: { url: 'https://comicvine.gamespot.com/api/', label: 'Open Comic Vine’s key page' },
  },
  // Soulseek has no sign-up page: the server makes the account the first
  // time a name it doesn't know signs in.
  SOULSEEK_USER: {
    lead: 'Needed for slskd. No sign-up: any free name works.',
    steps: [
      'Pick a user name and a password for Soulseek.',
      'slskd makes the account the first time it signs in.',
    ],
  },
};
