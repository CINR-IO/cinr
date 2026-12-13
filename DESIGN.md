# Design

The web app uses a language called **Stack**: a content app first, an admin tool second.
Artwork carries the colour and the chrome stays quiet. The TV app keeps the Auger/Silo look.

## Structure

- **Home** opens on a deck of the newest titles, then rows: downloading, coming up, series,
  films, live TV, TVs and connected apps. A row with nothing in it is not shown.
- **Libraries** are poster grids. A title opens in a sheet: from the bottom on a phone, from the
  side on a desktop.
- **Navigation** is a top bar on wide screens and a bar under the thumb below 1100px.
- Pages for switched-off modules, or ones an account cannot use, are not listed.

The stack is the one recurring motif: the home deck, the sign-in artwork, and live TV channels,
which show one card edge for each quality they carry.

## Logo

A stack of cards with a play button, beside the name in lower case: **cinr**, with no full stop.

| State | Where |
|---|---|
| Stack | Web header, app icons, TV channel screen |
| Fanned | Web loading screen, TV server and pairing screens, social cards |
| Front card and play only | Browser tab |

The lettering is outlined Bricolage Grotesque at weight 800, so it never depends on a font. The web
app draws it from `frontend/src/logo.tsx`, the sign-in page carries its own copy in
`internal/auth/login.go`, and the icons are in `frontend/public/` and `tv/app/`. The middle and back
cards, `#2A48BF` and `#1F3488`, are for the mark only. Do not recolour, stretch or add effects.

The logo files load without signing in; the list is `brandFiles` in `app.go`.

## Colour

| Role | Night | Day |
|---|---|---|
| Background | `#000000` | `#F5F6F8` |
| Surface | `#101217` | `#FFFFFF` |
| Raised | `#1C1F28` | `#E9EBF0` |
| Text | `#F3F4F7` | `#12141A` |
| Secondary text | `#9AA1B0` | `#575E6C` |
| Cobalt (primary action) | `#315CFD` | `#315CFD` |

A title without artwork gets a gradient derived from its name.

## Type

Headings use Bricolage Grotesque (OFL-1.1), bundled with the app. Everything else uses the
system font. The sign-in page loads nothing external and uses the system font throughout.

## Interaction requirements

- Sentence case. Buttons say what they do.
- Visible keyboard focus, labelled controls, 16px inputs, safe-area padding.
- Motion only answers a person's action, and stops with reduced motion.
- WCAG AA is the target; do not call a screen compliant without checking it.
