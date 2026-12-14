// The bar across the top: Live TV, Guide, Movies and Series.
import {go, type Tab} from './app';
import {clock} from './logic';
import {exitApp, isBack, Key} from './platform';
import {h, wordmark} from './ui';

const tabs: [Tab, string][] = [['live', 'Live TV'], ['guide', 'Guide'], ['movies', 'Movies'], ['series', 'Series']];

export function header(active: Tab, leave: () => void) {
  const at = tabs.map(t => t[0]).indexOf(active);
  let mark = at, focused = false;
  const items = tabs.map(([name, label], i) => {
    const el = h('div', 'tab', label);
    el.addEventListener('click', () => { if (name === active) return; go.tab(name); mark = i; });
    return el;
  });
  const title = h('p', 'playlist', '');
  const time = h('p', 'clock', clock(Math.floor(Date.now() / 1000)));
  const draw = () => items.forEach((el, i) => {
    el.classList.toggle('here', i === at);
    el.classList.toggle('on', focused && i === mark);
  });
  const blur = () => { focused = false; draw(); leave(); };
  draw();

  return {
    el: h('header', '', wordmark(), h('nav', 'tabs', ...items), title, time),
    get focused() { return focused; },
    focus() { focused = true; mark = at; draw(); },
    title(text: string) { title.textContent = text; },
    tick() { time.textContent = clock(Math.floor(Date.now() / 1000)); },
    key(code: number): boolean {
      if (code === Key.Left || code === Key.Right) {
        mark = Math.max(0, Math.min(tabs.length - 1, mark + (code === Key.Left ? -1 : 1)));
        draw();
      } else if (code === Key.Enter) {
        if (mark === at) blur(); else go.tab(tabs[mark][0]);
      } else if (code === Key.Down) blur();
      else if (isBack(code)) exitApp();
      return true;
    },
  };
}
