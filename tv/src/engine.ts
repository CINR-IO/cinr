// Playback. AVPlay on a Samsung TV, a <video> element anywhere else.

export interface Events {
  playing(): void;
  waiting(): void;
  failed(reason: string): void;
  /** A film or episode reached its end. Without this, ending is a failure. */
  ended?(): void;
}

export interface Engine {
  /** from is where to start, in seconds. */
  play(url: string, events: Events, from?: number): void;
  stop(): void;
  pause(paused: boolean): void;
  seek(seconds: number): void;
  /** Both in seconds, and 0 when not known. */
  position(): number;
  duration(): number;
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
  // AVPlay throws when asked in the wrong state.
  const ask = (fn: () => number) => { try { return (fn() || 0) / 1000; } catch (_) { return 0; } };
  return {
    stop,
    pause(paused) { try { if (paused) av.pause(); else av.play(); } catch (_) { /* not ready */ } },
    seek(seconds) { try { av.seekTo(Math.round(seconds * 1000)); } catch (_) { /* this stream cannot seek */ } },
    position: () => ask(() => av.getCurrentTime()),
    duration: () => ask(() => av.getDuration()),
    play(url, events, from = 0) {
      stop();
      const mine = current;
      const still = (fn: () => void) => () => { if (mine === current) fn(); };
      const fail = (error: unknown) => { if (mine === current) events.failed(String(error)); };
      try {
        av.open(url);
        av.setListener({
          onbufferingstart: still(events.waiting),
          onbufferingcomplete: still(events.playing),
          // A live stream that "completes" has stopped.
          onstreamcompleted: () => { if (mine !== current) return; if (events.ended) events.ended(); else fail('ended'); },
          onerror: fail,
        });
        av.setDisplayRect(0, 0, 1920, 1080);
        av.prepareAsync(still(() => {
          try {
            if (from > 0) { try { av.seekTo(Math.round(from * 1000)); } catch (_) { /* start at the beginning */ } }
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
    video.onplaying = video.onwaiting = video.onerror = video.onended = video.onloadedmetadata = null;
    video.removeAttribute('src');
    video.load();
  };
  const start = () => {
    const started = video.play();
    if (started) started.catch(() => { /* onerror reports it */ });
  };
  return {
    stop,
    pause(paused) { if (paused) video.pause(); else start(); },
    seek(seconds) { video.currentTime = seconds; },
    position: () => video.currentTime || 0,
    duration: () => (isFinite(video.duration) ? video.duration : 0),
    play(url, events, from = 0) {
      stop();
      video.onplaying = () => events.playing();
      video.onwaiting = () => events.waiting();
      video.onerror = () => events.failed('error');
      video.onended = () => { if (events.ended) events.ended(); else events.failed('ended'); };
      if (from > 0) video.onloadedmetadata = () => { video.currentTime = from; };
      video.src = url;
      start();
    },
  };
}
