import {renderSVG} from 'uqr';
import {request, type Code} from '../api';
import {go, save, saved} from '../app';
import {isBack, Key} from '../platform';
import {h, type Screen} from '../ui';

export function pairScreen(): Screen {
  const qr = h('div', 'qr');
  const code = h('p', 'code', '····-····');
  const address = h('p', 'lead', '');
  const note = h('p', 'note', 'Getting a code…');
  let timer = 0, closed = false;

  const later = (fn: () => void, seconds: number) => { clearTimeout(timer); if (!closed) timer = window.setTimeout(fn, seconds * 1000); };

  const start = () => {
    request<Code>(saved.server, '/api/tv/pair/start', {body: {name: 'Samsung TV', platform: 'tizen'}}).then(c => {
      if (closed) return;
      qr.innerHTML = renderSVG(c.verification_uri_complete, {border: 2});
      code.textContent = c.user_code;
      address.textContent = c.verification_uri;
      note.textContent = 'Scan the code with your phone, or open the address and type it. Approve only if the codes match.';
      poll(c.device_code, c.interval);
    }).catch(error => {
      if (closed) return;
      note.textContent = error.message + '. Trying again…';
      later(start, 10);
    });
  };

  const poll = (device: string, interval: number) => later(() => {
    request<{access_token: string}>(saved.server, '/api/tv/pair/token', {body: {device_code: device}}).then(result => {
      if (closed) return;
      save({token: result.access_token});
      go.live();
    }).catch(error => {
      if (closed) return;
      if (error.message === 'authorization_pending' || error.status === 0) poll(device, interval);
      else if (error.message === 'slow_down') poll(device, interval + 5);
      else if (error.message === 'access_denied') {
        note.textContent = 'That request was declined. A new code is on its way.';
        later(start, 5);
      } else start(); // the code ran out
    });
  }, interval);

  start();
  return {
    el: h('section', 'pair',
      h('div', 'pair-text', h('h1', 'wordmark', 'cinr.'), h('h2', '', 'Link this TV'), address, code, note, h('p', 'hint', 'Press Back to change the server address')),
      qr),
    key(k) {
      if (isBack(k)) { go.server(); return true; }
      return k === Key.Enter;
    },
    close() { closed = true; clearTimeout(timer); },
  };
}
