// A few DOM helpers and the list every screen uses.

export interface Screen {
  el: HTMLElement;
  /** Returns true when the key was used. */
  key(code: number, event: KeyboardEvent): boolean;
  keyUp?(code: number): void;
  close?(): void;
}

export function h<K extends keyof HTMLElementTagNameMap>(tag: K, className = '', ...children: (Node | string | null | undefined | false)[]): HTMLElementTagNameMap[K] {
  const el = document.createElement(tag);
  if (className) el.className = className;
  fill(el, ...children);
  return el;
}

/** The CINR logo. The fanned one is for the screens before the channels. */
export function wordmark(big = false): HTMLImageElement {
  const img = h('img', big ? 'wordmark big' : 'wordmark');
  img.src = big ? 'logo-fan.svg' : 'logo.svg';
  img.alt = 'CINR';
  return img;
}

export function fill(el: Element, ...children: (Node | string | null | undefined | false)[]) {
  el.textContent = '';
  for (const child of children) if (child || child === '') el.appendChild(typeof child === 'string' ? document.createTextNode(child) : child as Node);
}

/**
 * A list that only builds the rows on screen: playlists can hold tens of
 * thousands of channels, far more than an old TV can lay out.
 */
export class List<T> {
  el = h('div', 'list');
  index = 0;
  private top = 0;
  private items: T[] = [];
  private focused = false;

  constructor(private visible: number, private row: (item: T, index: number) => HTMLElement, private empty = 'Nothing here') {
    // For testing with a mouse.
    this.el.addEventListener('click', event => {
      const row = (event.target as Element).closest('.row');
      if (row) this.select(Number(row.getAttribute('data-index')));
    });
  }

  get item(): T | undefined { return this.items[this.index]; }

  set(items: T[], index = 0) {
    this.items = items;
    this.top = 0;
    this.select(index);
  }

  focus(on: boolean) {
    this.focused = on;
    this.draw();
  }

  select(index: number) {
    this.index = Math.max(0, Math.min(this.items.length - 1, index));
    if (this.index < this.top + 1) this.top = this.index - 1;
    if (this.index > this.top + this.visible - 2) this.top = this.index - this.visible + 2;
    this.top = Math.max(0, Math.min(this.items.length - this.visible, this.top));
    this.draw();
  }

  move(by: number) { this.select(this.index + by); }

  draw() {
    this.el.classList.toggle('focused', this.focused);
    if (!this.items.length) return fill(this.el, h('p', 'empty', this.empty));
    const rows = this.items.slice(this.top, this.top + this.visible).map((item, i) => {
      const index = this.top + i;
      const el = this.row(item, index);
      el.classList.add('row');
      el.classList.toggle('on', index === this.index);
      el.setAttribute('data-index', String(index));
      return el;
    });
    fill(this.el, ...rows);
  }
}
