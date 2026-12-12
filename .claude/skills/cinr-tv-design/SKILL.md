---
name: cinr-tv-design
description: Use when designing or building Cinr TV screens - the Auger/Silo look, remote focus, and support for old Samsung TVs.
---

# Cinr TV design

The TV app uses the Auger/Silo look. CINR's web app keeps its own "Cinema & Cobalt" design (`DESIGN.md`).
Do not mix the two.

## Source of truth

Read the Auger repo before building a screen: `src/theme.css`, `src/ui/`, `src/player/`,
`docs/tizen-platform.md`.

## Tokens (from `src/theme.css`)

| Role | Value |
| --- | --- |
| Background | `#000000` |
| Surface | `#0a0a0a` |
| Surface variant | `#0e0f12` |
| Elevated | `#15171c` |
| Text | `#ededed` |
| Secondary text | `rgba(237,237,237,0.6)` |
| Hairline | `rgba(255,255,255,0.12)` |
| Selected | `rgba(255,255,255,0.14)` |
| Error text | `#ff6961` |
| Motion | 120ms focus, 200ms page, 0ms with reduced motion |

Fonts: Inter and Roboto Mono, shipped with their licence files. Design at 1920x1080.

## Focus

- Focus is always visible: white ring or white platter with dark text, small scale up.
- Moving focus does not fetch data, except where a screen deliberately waits for the remote to rest.
- Back always goes somewhere sensible and focus returns to where it was.
- Act on Enter at key release, so a held press can be told apart.

## Old Samsung TVs (Tizen 5.0, Chromium 63)

Upstream Auger targets Tizen 8.0 and Chromium 108. Cinr also targets Chromium 63, which lacks:

- `AbortController` (needs a polyfill), `globalThis`, `flatMap`, `ResizeObserver`, `replaceChildren`
- CSS `gap` in flexbox, `inset`, `aspect-ratio`, `min()`, `max()`, `clamp()`, `:focus-visible`

Set the build target to `chrome63`. That changes syntax only; missing APIs and CSS still need fixes.
Desktop browser tests do not prove TV behaviour. Check on a real set.

## Playback on Samsung

AVPlay draws under the web layer and cannot send custom headers. Read `docs/tizen-platform.md`.

## Licence and names

- Copied Auger code keeps its copyright and AGPL notices.
- Use Cinr's own name and logo. Do not ship Silo, Jellyfin, Emby or Auger brand assets.
