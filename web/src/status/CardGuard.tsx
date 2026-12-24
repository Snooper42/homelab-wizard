// One of Home's cards on its own: a figure that can't be read is said in that card, and the cards beside it stay (the
// owner, Dec 21: all three went, nothing in their place).
import { Component, type ComponentChildren } from 'preact';
import { useState } from 'preact/hooks';
import { Card } from '../parts/Card';
import { HomeMark } from './HomeMark';

/** The card whose figure can't be read: its name, two words, and the reason to copy (never logged or sent). */
export function Unread({ id, name, why, plain }: { id: string; name: string; why: string; plain?: boolean }) {
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    try {
      if (window.runtime?.ClipboardSetText) await window.runtime.ClipboardSetText(why); else await navigator.clipboard.writeText(why);
      setCopied(true);
    } catch { /* the reason stays on hover */ }
  };
  return (
    <Card kind="tile ovcard unread" id={id}>
      <div class="anthead"><HomeMark of={/Apps$/.test(id) ? 'apps' : /Backups$/.test(id) ? 'backups' : 'machine'} /><h2>{name}</h2></div>
      <div class={'antfig ' + (plain ? 'muted' : 'warn')} title={why}>Can’t read</div>
      <div class="antline"><button type="button" class="linkbtn" onClick={copy}>{copied ? 'Copied' : 'Copy details'}</button></div>
    </Card>
  );
}

interface Props { id: string; name: string; children?: ComponentChildren }

export class CardGuard extends Component<Props, { why: string }> {
  state = { why: '' };
  // The drawing that failed: only the next one tries again, so a figure that keeps failing can't loop.
  private failed: ComponentChildren = undefined;

  componentDidCatch(e: unknown) {
    this.failed = this.props.children;
    const err = e instanceof Error ? e : new Error(String(e));
    this.setState({ why: `${this.props.name}: ${err.name}: ${err.message}${err.stack ? '\n' + err.stack.split('\n').slice(0, 6).join('\n') : ''}` });
  }

  componentDidUpdate() {
    if (this.state.why && this.props.children !== this.failed) this.setState({ why: '' });
  }

  render() {
    return this.state.why ? <Unread id={this.props.id} name={this.props.name} why={this.state.why} /> : this.props.children;
  }
}
