/** Where Open takes an app: its address, or this machine's, at the page a new one starts on (Pocket ID's /setup, until
 * someone has an account); '' when it has no page. */
export function openAt(a: api.AppStatus): string {
  const at = a.address ? 'https://' + a.address : a.url || '';
  return at && at + (a.start || '');
}
