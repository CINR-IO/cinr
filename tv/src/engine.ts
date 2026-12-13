// Playback. AVPlay on a Samsung TV, a <video> element anywhere else.

export interface Events {
  playing(): void;
  waiting(): void;
  failed(reason: string): void;
}

export interface Engine {
  play(url: string, events: Events): void;
  stop(): void;
}

export function engine(): Engine {
  if (!window.webapis?.avplay) return html();
  // The <video> element is only for browsers.
  document.getElementById('video')?.setAttribute('hidden', '');
  return avplay(window.webapis.avplay);
}

function avplay(av: any): Engine {
  // Callbacks from an earlier channel can arrive after the next has started.
  let current = 0;
  const stop = () => {
    current++;
    try { av.stop(); } catch (_) { /* nothing playing */ }
    try { av.close(); } catch (_) { /* nothing open */ }
  };
  return {
    stop,
    play(url, events) {
      stop();
      const mine = current;
      const live = (fn: () => void) => () => { if (mine === current) fn(); };
      const fail = (error: unknown) => { if (mine === current) events.failed(String(error)); };
      try {
        av.open(url);
        av.setListener({
          onbufferingstart: live(events.waiting),
          onbufferingcomplete: live(events.playing),
          // A live stream that "completes" has stopped.
          onstreamcompleted: () => fail('ended'),
          onerror: fail,
        });
        av.setDisplayRect(0, 0, 1920, 1080);
        av.prepareAsync(live(() => {
          try {
            av.play();
            events.playing();
          } catch (e) { fail(e); }
        }), fail);
      } catch (e) {
        // Report after returning, so the caller has finished setting up.
        setTimeout(() => fail(e), 0);
      }
    },
  };
}

function html(): Engine {
  const video = document.getElementById('video') as HTMLVideoElement;
  const stop = () => {
    video.onplaying = video.onwaiting = video.onerror = video.onended = null;
    video.removeAttribute('src');
    video.load();
  };
  return {
    stop,
    play(url, events) {
      stop();
      video.onplaying = () => events.playing();
      video.onwaiting = () => events.waiting();
      video.onerror = () => events.failed('error');
      video.onended = () => events.failed('ended');
      video.src = url;
      const started = video.play();
      if (started) started.catch(() => { /* onerror reports it */ });
    },
  };
}
