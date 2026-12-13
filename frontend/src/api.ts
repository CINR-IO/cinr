import {useCallback, useEffect, useRef, useState} from 'react';

/** Calls the API. Errors carry the server's own words, which are safe to show. */
export async function api<T = any>(path: string, body?: unknown, method = body === undefined ? 'GET' : 'POST'): Promise<T> {
  const r = await fetch(path, {
    method, headers: {'Content-Type': 'application/json', 'X-CINR-Action': 'web'},
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (r.status === 401) { location.href = '/login'; }
  if (!r.ok) throw Error((await r.text()).trim() || r.statusText);
  const text = await r.text();
  return (text ? JSON.parse(text) : null) as T;
}

/** Runs actions one at a time and keeps the message to show afterwards. */
export function useAction() {
  const [message, setMessage] = useState('');
  const [failed, setFailed] = useState(false);
  const [busy, setBusy] = useState(false);
  const run = useCallback(async (action: () => Promise<string | void>) => {
    setBusy(true); setMessage(''); setFailed(false);
    try { setMessage(await action() || ''); }
    catch (e) { setFailed(true); setMessage(e instanceof Error ? e.message : String(e)); }
    finally { setBusy(false); }
  }, []);
  return {message, failed, busy, run, setMessage};
}

/** Loads a value, reloading on request and optionally on a timer. */
export function useLoad<T>(path: string | null, every = 0) {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState('');
  const latest = useRef(path);
  latest.current = path;
  const reload = useCallback(async () => {
    if (!path) return;
    try {
      const value = await api<T>(path);
      if (latest.current === path) { setData(value); setError(''); }
    } catch (e) {
      if (latest.current === path) setError(e instanceof Error ? e.message : String(e));
    }
  }, [path]);
  useEffect(() => {
    reload();
    if (!every) return;
    const timer = setInterval(reload, every);
    return () => clearInterval(timer);
  }, [reload, every]);
  return {data, error, reload};
}
