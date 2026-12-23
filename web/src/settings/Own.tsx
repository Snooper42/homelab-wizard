import { render } from '../parts/guard';
import { Lock } from './Lock';
import { Push } from './Push';

/** What a page of Settings keeps for this very device, on the web page: its alerts, its lock. */
export const mountOwn = (el: Element, page: string) => render(page === 'Alerts' ? <Push /> : page === 'Devices' && window.phoneLock ? <Lock /> : null, el);
