import { onPhone, remote } from '../core';

const loopback = /^(localhost|127\.0\.0\.1|\[::1\])$/;
/** Whether this window reaches what answers on the homelab's computer alone: the app there, or the web page opened on it. */
const onHost = () => !remote() || (onPhone() && loopback.test(location.hostname));
/** This machine's address of an app; '' on another device when it answers on the computer alone (its localhost isn't theirs). */
const local = (a: { url?: string }) => (a.url && !onHost() && loopback.test(new URL(a.url).hostname) ? '' : a.url || '');
/** An app with a page, but only on the homelab's computer, seen from another device. */
export const onlyThere = (a: api.AppStatus) => !a.address && !!a.url && !local(a);
/** An app's address on this machine beside its own one, for when the domain does not answer; '' when there is no second. */
export const besides = (a: api.AppStatus) => (a.address ? local(a) : '');

/** Where Open takes an app: its address, or this machine's, at the page a new one starts on (Pocket ID's /setup, until
 * someone has an account); '' when it has no page to open here. */
export function openAt(a: api.AppStatus): string {
  const at = a.address ? 'https://' + a.address : local(a);
  return at && at + (a.start || '');
}

/** Where Open takes an app just installed: as everywhere else once Status has it, else this machine's address. */
export const openNew = (s: api.Started, st?: api.AppStatus): string => (st ? openAt(st) : local(s));
