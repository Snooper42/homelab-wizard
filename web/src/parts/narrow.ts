import { useEffect, useState } from 'preact/hooks';
import { narrowScreen } from '../core';

/** Whether the window is a phone's width now: it follows the phone being turned, and the window being widened. */
export function useNarrow(): boolean {
  const [narrow, set] = useState(narrowScreen.matches);
  useEffect(() => {
    const on = () => set(narrowScreen.matches);
    narrowScreen.addEventListener('change', on);
    return () => narrowScreen.removeEventListener('change', on);
  }, []);
  return narrow;
}
