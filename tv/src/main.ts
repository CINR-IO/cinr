import {go, screen, setRoutes} from './app';
import {Key, registerKeys} from './platform';
import {guideScreen} from './screens/guide';
import {libraryScreen} from './screens/library';
import {liveScreen} from './screens/live';
import {pairScreen} from './screens/pair';
import {serverScreen} from './screens/server';

setRoutes({
  server: serverScreen,
  pair: pairScreen,
  tab: name => name === 'live' ? liveScreen() : name === 'guide' ? guideScreen() : libraryScreen(name === 'movies' ? 'movie' : 'series'),
});

document.addEventListener('keydown', event => {
  const current = screen();
  // While typing, the keys that edit text stay with the text field.
  const typing = event.target instanceof HTMLInputElement;
  if (typing && (event.keyCode === Key.Left || event.keyCode === Key.Right || event.keyCode === Key.Backspace)) return;
  if (current?.key(event.keyCode, event)) event.preventDefault();
});
document.addEventListener('keyup', event => screen()?.keyUp?.(event.keyCode));

registerKeys();
go.start();
