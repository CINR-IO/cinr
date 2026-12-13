import {request} from '../api';
import {go, save, saved} from '../app';
import {serverAddress} from '../logic';
import {exitApp, isBack, Key} from '../platform';
import {h, type Screen} from '../ui';

export function serverScreen(message = ''): Screen {
  const input = h('input', 'address');
  input.type = 'url';
  input.placeholder = '192.168.1.10:18080';
  input.value = saved.server;
  input.setAttribute('aria-label', 'CINR address');
  const note = h('p', 'note', message);
  const button = h('div', 'button on', 'Connect');
  let busy = false, closed = false;

  const connect = () => {
    const server = serverAddress(input.value);
    if (!server) { note.textContent = 'Enter the address you open CINR on.'; input.focus(); return; }
    if (busy) return;
    busy = true;
    input.blur();
    note.textContent = 'Connecting…';
    request<string>(server, '/healthz', {timeout: 8000}).then(answer => {
      if (closed) return;
      if (String(answer).trim() !== 'ok') throw new Error('not CINR');
      // A token belongs to the server that gave it.
      if (server !== saved.server) save({server, token: '', playlist: 0});
      go.start();
    }).catch(() => {
      if (closed) return;
      busy = false;
      note.textContent = 'No CINR answered at ' + server;
    });
  };
  button.addEventListener('click', connect);

  setTimeout(() => input.focus(), 50);
  return {
    el: h('section', 'center',
      h('h1', 'wordmark', 'cinr.'),
      h('p', 'lead', 'Enter the address of your CINR server'),
      input, button, note),
    key(code) {
      if (code === Key.Enter || code === Key.ImeDone) { connect(); return true; }
      if (code === Key.ImeCancel) { input.blur(); return true; }
      if (code === Key.Up) { input.focus(); return true; }
      if (code === Key.Down) { input.blur(); return true; }
      // Backspace edits the address; Back leaves the app.
      if (isBack(code) && code !== Key.Backspace) { exitApp(); return true; }
      return false;
    },
    close() { closed = true; },
  };
}
