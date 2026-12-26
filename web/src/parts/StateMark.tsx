/** How a thing stands, at a glance (the owner, Dec 26: crafted icons for critical, medium and all good): a green shield, an
 * amber triangle, a red octagon. Each has its own shape, so it reads without its colour; what it opens says the rest
 * (status/StatePop.tsx). */
export type State = 'ok' | 'warn' | 'bad';
const shapes: Record<State, { body: string; half: string; sign: string }> = {
  ok: { body: 'M12 2.6 19.6 5.4V11c0 5-3.1 8.7-7.6 10.4C7.5 19.7 4.4 16 4.4 11V5.4z', half: 'M12 2.6 19.6 5.4V11c0 5-3.1 8.7-7.6 10.4z', sign: 'M8.3 11.9l2.6 2.6 4.9-5.1' },
  warn: { body: 'M12 4 21 19.6H3z', half: 'M12 4 21 19.6H12z', sign: 'M12 9.4v4.2M12 16.7v.01' },
  bad: { body: 'M8.2 2.8h7.6l5.4 5.4v7.6l-5.4 5.4H8.2l-5.4-5.4V8.2z', half: 'M12 2.8h3.8l5.4 5.4v7.6l-5.4 5.4H12z', sign: 'M12 7.3v5.5M12 16.5v.01' },
};
export const StateMark = ({ of }: { of: State }) =>
  <span class={'statemark ' + of} aria-hidden="true"><svg viewBox="0 0 24 24"><path class="body" d={shapes[of].body} /><path class="half" d={shapes[of].half} /><path class="sign" d={shapes[of].sign} /></svg></span>;
