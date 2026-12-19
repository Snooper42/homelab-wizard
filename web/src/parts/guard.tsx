// Every mount draws through this render: a part that throws while drawing shows a line with Try again in its place,
// where Preact alone leaves the page half drawn until the app restarts (the owner, Dec 19: Library went black after a
// resize and stayed so). The error's text is on hover and Copy, for the owner to send; it is never logged or sent.
import { Component, render as draw, type ComponentChildren, type VNode } from 'preact';
import { useState } from 'preact/hooks';

interface GuardState { error: string }

function Broken({ error, again }: { error: string; again: () => void }) {
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    try {
      if (window.runtime?.ClipboardSetText) await window.runtime.ClipboardSetText(error); else await navigator.clipboard.writeText(error);
      setCopied(true);
    } catch { /* the text stays on hover */ }
  };
  return (
    <p class="guardnote" role="alert">
      <span class="bad" title={error}>Couldn’t show this</span>
      <button type="button" class="small" onClick={again}>Try again</button>
      <button type="button" class="linkbtn" onClick={copy}>{copied ? 'Copied' : 'Copy details'}</button>
    </p>
  );
}

export class Guard extends Component<{ children?: ComponentChildren }, GuardState> {
  state: GuardState = { error: '' };
  // The drawing that failed: only another one tries again, so a part that keeps throwing can't loop.
  private failed: ComponentChildren = undefined;

  componentDidCatch(e: unknown) {
    this.failed = this.props.children;
    const err = e instanceof Error ? e : new Error(String(e));
    this.setState({ error: `${err.name}: ${err.message}${err.stack ? '\n' + err.stack.split('\n').slice(0, 6).join('\n') : ''}` });
  }

  // New props from outside (a screen drawing again: another tab, fresh data) try once more.
  componentDidUpdate() {
    if (this.state.error && this.props.children !== this.failed) this.setState({ error: '' });
  }

  render() {
    return this.state.error ? <Broken error={this.state.error} again={() => this.setState({ error: '' })} /> : this.props.children;
  }
}

/** Preact's render, guarded: null still empties the box. */
export function render(v: VNode | null | false | undefined | '', el: Element | DocumentFragment) {
  draw(v ? <Guard>{v}</Guard> : null, el);
}
