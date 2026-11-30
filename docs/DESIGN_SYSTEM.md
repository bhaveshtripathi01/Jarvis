# Jarvis design system

Jarvis is a local career workspace organized around discovery, recommendations and resume review. The redesign starts with the verified Phase 5 checkpoint. This workspace has no hosted deployment.

## Tokens

| Token | Value and use |
|---|---|
| Primary | `#5145D9` for primary actions and selection. Softer `#EEECFF` backgrounds use darker indigo text. |
| Canvas and surface | `#F6F7FB` canvas and white panels. |
| Text and border | `#202133` main text, `#62667B` secondary text and `#E5E7EE` boundaries. |
| Type | Inter where locally available, with Segoe UI and Arial fallbacks. Compact headings, body text near 15px and tabular metric numerals. |
| Spacing | 4px and 8px base rhythm with compact controls, consistent panel padding and restrained shadow. |
| Semantics | Green for documented positive status, amber for review and red for unavailable or destructive actions. Labels accompany color. |

## Components and layouts

- The Shell provides persistent navigation, active pages, breadcrumbs, collapse and a keyboard-controlled mobile drawer. Upcoming features appear as text in the navigation.
- Workspace primitives provide headings, icon buttons, status pills, empty states, skeletons and company initials. Existing Card provides the shared surface. Lucide React supplies functional icons and the Jarvis wordmark uses three original CSS strokes.
- Native dialogs are labeled and restore focus. Save, upload, sync and review actions report outcomes. Motion respects reduced-motion settings.
- Discover Jobs and Saved Jobs share a paginated split pane with desktop details and an explicit mobile back action. Sources and import open in separate dialogs.
- Recommendations and Settings share the existing matching API and review components. Recommendation details keep compatibility, evidence and eligibility separate.
- Resume upload and preview sit alongside editable extracted profile sections. PDFs render as bounded first-page PNGs on the local API. DOCX previews display locally extracted source excerpts. The original remains a private download.
- Baseline before captures and final synthetic-only captures are kept outside the repository in `/tmp/jarvis-ui-review`.

## Data semantics

Overview counts come from exact database queries. Strong matches are current compatibility scores of at least 80, and unpublished dates stay unknown. Discover Jobs queries stored results. Board registration, sync and manual import populate those results through separate workflows. The system supports Greenhouse, Lever and Ashby public boards. Employment and experience filters use available extracted metadata or explicitly labeled text. Listings with unknown values stay distinguishable.

Lucide React is pinned at 0.468.0 and distributed under the ISC license. The application does not fetch a web font at runtime. The API image uses locally installed Liberation fonts for standard PDF font substitution. [Alpine Liberation Fonts package](https://pkgs.alpinelinux.org/package/v3.23/main/x86_64/font-liberation) The local visual fixture is synthetic and is removed after checks.

## Motion and interaction design

The pre-motion redesign baseline was captured in Chrome from the local Compose build. At desktop Lighthouse `/dashboard`: performance 100, accessibility 100, FCP 0.2 s, LCP 0.2 s, TBT 0 ms, CLS 0, and total transfer 194 KiB. These figures are a local synthetic run, not a production benchmark. Baseline page captures are outside Git under `/tmp/jarvis-ui-review/motion-before`.

The dependency decision is to use the MIT-licensed `motion` React engine, pinned at 14.14.0, and a local adaptation of Magic UI's MIT `NumberTicker` pattern for real API-backed values; retain the copyright/license notice with the adapted component in `components/workspace/NOTICE.md`. Motion Primitives' MIT disclosure and animated-number examples informed an accessible local disclosure built on the existing Motion dependency. Motion's LazyMotion documentation guided the `motion/react-m` component imports and `domAnimation` feature bundle. No other animation package was added.

The references were reviewed for fit and licensing: [Motion](https://motion.dev/docs/react), [Motion Primitives](https://motion-primitives.com/docs/disclosure), [Magic UI Number Ticker](https://magicui.design/docs/components/number-ticker), [Animate UI](https://github.com/imskyleen/animate-ui/blob/main/LICENSE.md), [Aceternity UI licensing](https://ui.aceternity.com/licence), [React Bits licensing](https://github.com/DavidHDev/react-bits/blob/main/LICENSE.md), [shadcn/ui](https://ui.shadcn.com/docs), [Vercel Geist](https://vercel.com/geist), and [v0 terms](https://v0.dev/terms). Motion+ `AnimateNumber` and premium Motion Primitives are paid; Animate UI and React Bits source carry Commons Clause restrictions; Aceternity has separate free and premium licensing. Those components were not copied or installed. shadcn is treated as an open-code distribution model; Geist is a design reference. v0 is not used and no hosted runtime assets are introduced.

`WorkspaceMotion` wraps the interactive shell in `LazyMotion`/`domAnimation`, exposed through `lib/motion.ts` timing, easing, spring, stagger, progress, and entrance/exit tokens. `MotionConfig reducedMotion="user"` and global `prefers-reduced-motion` CSS rules suppress or shorten motion. Route data fetching and the dashboard remain server rendered; animation code is scoped to shell and interaction surfaces.

Implemented motion communicates state changes: dashboard welcome entrance and real metric count-up; sidebar collapse and active-route indicator; short route transitions; job row hover/selection and detail-pane transitions; bookmark state change; compatibility number transitions; resume drop-target and actual upload progress; lightweight loading shimmer; dialog entry; and expandable matching evidence. The local `MotionDisclosure` keeps semantic button, region, and `aria-expanded` state. The animated number exposes a stable accessible value and clamps nonnegative counts. Motion is otherwise event-driven; no ambient particles, parallax, cursor effects, or continuously moving dashboard background were introduced. CSS uses transforms and opacity for small transitions; explicit dimensions are animated only for content disclosure.

### Welcome banner orbital accent

The welcome illustration retains its 270×220 art region, 240px and 174px rings, existing indigo/lavender colors, and 88px compass card. The outer ring and its 12px satellite rotate clockwise once per 24 seconds; the inner ring and its 7px satellite rotate anticlockwise once per 16 seconds. The compass card floats 4px and tilts smoothly from −9° to +5° and back every 5 seconds. Ring and satellite remain in the same transform group so their spacing is fixed. The banner copy, CTA and layout do not share these transforms; entrance opacity/scale is limited to the illustration.

Motion durations and repeat/easing behavior are centralized in `lib/motion.ts`. Motion playback controls pause at their current transforms when the artwork leaves the viewport, the document becomes hidden, or the user selects the labeled pause control. Returning to view resumes the same animation phase. `useReducedMotion` disables continuous motion for users who request it, and the pause control reports that state. Motion runs on animation frames without React state updates; React state changes only on explicit pause, reduced-motion, intersection, or visibility changes.

Chrome verified both rotation directions, compass motion, stationary heading bounds, manual pause/resume, hidden-document pause/resume, offscreen pause/resume, and the 390px layout with no horizontal overflow. Captures are in `/tmp/jarvis-ui-review/orbital/` and are synthetic/local only.

Actual upload percentage and extraction status are sourced from the existing upload request and backend processing-status API; animation reflects that state and does not synthesize progress. Skeleton shimmer is limited to loading state. Keyboard, dialog focus, and existing API behavior remain unchanged.

### Measured verification

The production Compose web image was rebuilt without cache using Next.js 16.4.6/Turbopack; TypeScript and all 11 routes passed. Frontend `npm run typecheck` and `npm run lint` passed. Headless Chrome exercised the persisted synthetic-data workflows at 1440×900, 1920×1080, 1280×800, 768×1024, and 390×844. Dashboard, discovery, selected job details, recommendations, comparison, saved jobs, resume preview/correction/version upload, settings, mobile navigation, error, loading, and empty states were captured. All viewport overflow checks passed; axe WCAG 2.1 A/AA reported zero violations for tested pages and dialogs. The browser setup cleaned its synthetic records and resume afterward. Screenshots and Lighthouse JSON are local and excluded from Git under `/tmp/jarvis-ui-review/motion-before` and `/tmp/jarvis-ui-review/motion-after`.

| Local desktop Lighthouse `/dashboard` | Before motion | After motion | Change |
|---|---:|---:|---:|
| Performance / accessibility | 100 / 100 | 100 / 100 | unchanged |
| FCP / LCP | 0.2 s / 0.2 s | 0.2 s / 0.2 s | unchanged at Lighthouse display precision |
| TBT / CLS | 0 ms / 0 | 0 ms / 0 | unchanged |
| Total transfer | 194 KiB | 244 KiB | +50 KiB |
| Dashboard script transfer | 171,700 B | 220,676 B | +48,976 B |

The Lighthouse comparison measures the whole dashboard bundle before and after this interaction refinement, not an isolated `motion` package chunk; the change includes the additional interactive UI code. It is a single local synthetic run and not a production performance guarantee. The local feature capture set is `/tmp/jarvis-ui-review/motion-after`; no short video was saved because the available Chrome/host setup did not provide a video recording utility.

### Limitations

Animation was visually inspected in Chrome screenshots and interaction flows; no frame-by-frame profiler trace was recorded. Lighthouse is a single local desktop measurement. Browser tests used synthetic fixture data and verified UI interaction paths, not employer board coverage. Reduced motion is implemented through both Motion's user preference configuration and CSS media queries; specific assistive technologies beyond axe checks were not exercised.
