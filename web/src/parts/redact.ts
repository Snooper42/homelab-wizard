// What looks like a password, a token or a key in a log goes before the log is copied: it is on its way to someone else.
// The same patterns as the homelab's own (internal/explain, Redact).
const secrets: [RegExp, string][] = [
  [/((?:bearer|basic)\s+)[a-z0-9._~+/=-]{8,}/gi, '$1…'],
  [/((?:password|passwd|secret|token|api[_-]?key)["']?\s*[:=]\s*["']?)[^\s"',;&]+/gi, '$1…'],
  [/(:\/\/[^:/@\s]+:)[^@\s]+(@)/g, '$1…$2'],
  [/((?:temporary|initial|generated|default|admin|administrator)\s+password\b[^:\n]{0,60}:\s*)[^\s"']+/gi, '$1…'],
];

export const redact = (log: string): string => secrets.reduce((l, [re, to]) => l.replace(re, to), log);
