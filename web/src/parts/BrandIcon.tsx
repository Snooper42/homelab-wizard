// One mark for anything the app names (the owner, Nov 29): an app by its logo (web/dist/applogos, made from the
// iPhone app's), a service, bank, card or payee by its brand (finances/logos.ts, simple-icons, CC0), and anything
// else by letters of its own in a colour its name picks. Every one is drawn from this computer: nothing is fetched.
// Four sizes, one squircle tile each, with the same hairline in light and dark.

import { AppMark } from './AppMark';
import { brandOf, Mark } from '../finances/Mark';

export type BrandSize = 'xs' | 'sm' | 'md' | 'lg';

export interface BrandIconProps {
  /** What it is called: the app's or the brand's name (the letters, when nothing else). */
  name: string;
  /** An app, by its catalog ID: its logo. */
  app?: string;
  /** The app's own icon the computer kept (internal/appicon), for an app without a logo shipped. */
  icon?: string;
  /** A brand, by its key; else the one its name says, if any. */
  brand?: string;
  size?: BrandSize;
}

export function BrandIcon({ name, app, icon, brand, size = 'md' }: BrandIconProps) {
  if (app) return <span class={'brandicon ' + size}><AppMark id={app} name={name} icon={icon || ''} small={size !== 'lg'} /></span>;
  return <span class={'brandicon ' + size}><Mark brand={brand ?? brandOf(undefined, name)} name={name} size={size === 'md' ? undefined : size} auto /></span>;
}
