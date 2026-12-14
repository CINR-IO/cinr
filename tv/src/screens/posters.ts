// A grid of posters that only builds what is on screen and fetches a page at a
// time: a playlist can hold tens of thousands of films.
import type {Title, Titles} from '../api';
import {fill, h} from '../ui';

export interface Card extends Title { kind?: string; position?: number; duration?: number }

export const columns = 6;
const shownRows = 2;
export const pageSize = 60;

export function art(t: Title): HTMLElement {
  const box = h('div', 'art', h('span', '', t.name));
  if (t.poster) {
    const img = h('img');
    img.alt = '';
    img.onload = () => { fill(box, img); };
    img.src = t.poster;
  }
  return box;
}

export class Posters {
  el = h('div', 'posters');
  index = 0;
  total = 0;
  private top = 0;
  private focused = false;
  private items: (Card | undefined)[] = [];
  private asked: Record<number, boolean> = {};
  private built: Record<string, HTMLElement> = {};
  private turn = 0;
  private source: ((offset: number) => Promise<Titles>) | undefined;
  private empty = 'Nothing here';

  constructor(private failed: (message: string) => void, private chosen: () => void) {
    // For testing with a mouse.
    this.el.addEventListener('click', event => {
      const card = (event.target as Element).closest('.card');
      if (card) { this.select(Number(card.getAttribute('data-index'))); this.chosen(); }
    });
  }

  get item(): Card | undefined { return this.items[this.index]; }

  /** Shows a list that is already here. */
  set(items: Card[], empty?: string) {
    this.reset(empty);
    this.items = items;
    this.total = items.length;
    this.draw();
  }

  /** Shows a list the server holds. */
  load(source: (offset: number) => Promise<Titles>, empty?: string) {
    this.reset(empty);
    this.source = source;
    this.fetch(0);
    this.draw();
  }

  private reset(empty = 'Nothing here') {
    this.turn++;
    this.source = undefined;
    this.items = [];
    this.asked = {};
    this.built = {};
    this.total = this.index = this.top = 0;
    this.empty = empty;
  }

  private fetch(page: number) {
    if (!this.source || this.asked[page]) return;
    this.asked[page] = true;
    const mine = this.turn;
    this.source(page * pageSize).then(result => {
      if (mine !== this.turn) return;
      this.total = result.total;
      result.items.forEach((item, i) => { this.items[page * pageSize + i] = item; });
      this.draw();
    }).catch(error => {
      if (mine !== this.turn) return;
      this.asked[page] = false;
      this.failed(error.message);
    });
  }

  focus(on: boolean) {
    this.focused = on;
    this.draw();
  }

  select(index: number) {
    this.index = Math.max(0, Math.min(this.total - 1, index));
    const row = Math.floor(this.index / columns);
    if (row < this.top) this.top = row;
    if (row >= this.top + shownRows) this.top = row - shownRows + 1;
    this.draw();
  }

  draw() {
    this.el.classList.toggle('focused', this.focused);
    if (!this.total) {
      const waiting = this.source && this.asked[0] && !this.items.length;
      return fill(this.el, h('p', 'empty', waiting ? 'Loading…' : this.empty));
    }
    const start = this.top * columns;
    const cards: HTMLElement[] = [];
    for (let i = start; i < Math.min(this.total, start + columns * shownRows); i++) {
      const item = this.items[i];
      if (!item) this.fetch(Math.floor(i / pageSize));
      const key = item ? item.id : 'empty' + i;
      let card = this.built[key];
      if (!card) {
        const bar = h('i');
        if (item && item.duration) bar.style.width = Math.round(Math.min(1, (item.position || 0) / item.duration) * 100) + '%';
        card = this.built[key] = h('div', 'card',
          item ? art(item) : h('div', 'art'),
          item && item.duration ? h('span', 'progress', bar) : null,
          h('p', 'name', item ? item.name : ''),
          h('small', '', item ? [item.year, item.rating ? '★ ' + item.rating : ''].filter(Boolean).join('   ') : ''));
      }
      card.classList.toggle('on', i === this.index);
      card.setAttribute('data-index', String(i));
      cards.push(card);
    }
    fill(this.el, ...cards);
  }
}
