# Design

CINR uses the **Cinema & Cobalt** visual language: neutral navigation and content
surfaces, module-coloured full-width headers and consistent cobalt controls.

## Base palette

| Colour | Value | Role |
|---|---|---|
| Obsidian | `#101114` | Dark background |
| Graphite | `#20232A` | Dark surfaces |
| Cobalt | `#315CFD` | Primary actions and selection |
| Silver | `#B8BFC9` | Secondary text and neutral accents |
| Porcelain | `#F5F5F0` | Light content and dark-mode foreground |

## Module accents

| Module | Value |
|---|---|
| Television | `#35C5F4` |
| Movies | `#FFC230` |
| Indexers | `#E88B42` |
| Downloads | `#729CF5` |
| Discovery and collections | `#9294E8` |
| Monitoring | `#5CD6A2` |

Additional module colours belong to the extension design and should not imply
that those modules are implemented.

## Interaction requirements

Support responsive desktop/mobile layouts, poster grids and light/dark/system
appearance. Use clear labels, accessible control names, visible keyboard focus and
suitable foreground contrast on coloured headers. Toggles and primary actions use
cobalt consistently. WCAG AA is the accessibility target; do not describe individual
screens as compliant without corresponding validation.

Keep implementation details out of normal user workflows unless they support a
meaningful configuration decision. Separate implemented behaviour from future design goals.
