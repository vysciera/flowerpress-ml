> **Historical note:** This document records earlier implementation milestones. `new-internal.7` removes runtime compatibility behavior described here. Current canonical behavior is defined in `docs/CANONICAL_CUTOVER.md` and `docs/ARCHITECTURE.md`.

# Editor, Artifact projects, and House

## Markdown and project publication

Project descriptions, project bodies, and the About page use the same renderer. Raw HTML is escaped. Supported block and inline features include headings with stable anchors, paragraphs, ordered/unordered/task lists, blockquotes, fenced code, tables, thematic rules, images, links, inline code, emphasis, strikethrough, underline, autolinks, and footnotes.

Underline uses paired plus signs:

```markdown
++underlined text++
```

Stable references use the following forms:

```markdown
[[project:42|display label]]
[[project:resource-key|display label]]
[[image:image-id|display label]]
```

Numeric project references route through `/project-id/:id` and resolve to the current canonical route. Backlink and House scanners inspect both project descriptions and bodies.

Flowerpress layout directives:

```markdown
::: align-left
Text.
:::

::: align-center
Text.
:::

::: align-right
Text.
:::

::: pagebreak
```

Draft projects may be saved without a description or body. A description remains optional for publication. Published Articles and Collections require body content; Collections also require an image. Published Artifacts require at least one image, audio file, or document.

Article reading mode is an author setting. Paged mode uses authored `::: pagebreak` boundaries and stable `?page=N` URLs. Continuous mode renders the complete article. Visitors do not receive a mode switch, and print output always includes the complete article.

The Relationships editor includes a visitor-visibility switch for the public `referenced by` section. Disabling it suppresses backlinks for ordinary visitors while retaining them for the owner and authorized review sessions.

## Animated GIF behavior

GIF is accepted anywhere the image pipeline accepts JPEG, PNG, or WebP. The original is never flattened. Processing records frame count and total duration, creates a first-frame PNG poster, and preserves frames in ImageMagick derivatives. Archive thumbnails and reduced-motion contexts use the poster; project views and the lightbox can use an animated original or derivative.

Embedded capture dates are opt-in for each project edit session. The capture-date checkbox is unchecked by default, including when an existing project is reopened.

## Artifact projects

Artifact is a media-first project type with an explicit owner-selected subtype: `image`, `audio`, or `file`. The subtype controls both validation and which editor sections are available. The public register presents that subtype, `title`, and `date`, followed by a large unfilled media field and a separately headed description field. A blank Artifact title is normalized to `untitled`.

An Artifact may contain:

- One, two, or three images for a single study, diptych, or triptych. Diptychs may be arranged side by side or stacked; triptychs use three vertical panels. The owner may suppress image titles, dates, descriptions, and camera information in the Artifact view while preserving all information in the inspection lightbox.
- One audio asset, optionally paired with a dedicated uploaded thumbnail used as its cover. Without a thumbnail, the active favicon is used. Playback uses the shared project audio player and exposes the original download when enabled.
- One document or downloadable file, optionally paired with a dedicated uploaded thumbnail used as its icon. Without a thumbnail, the active favicon is used. The icon enlarges subtly on hover; supported PDF/TXT files open in their viewer and other formats download.

Image media and file/audio media are mutually exclusive. A dedicated thumbnail does not count as an Artifact image and remains available for file/audio presentation.

Artifact projects retain the normal publication, revision, password, review-link, relationship, grouping, and exhibition systems. They do not require prose content.

## House

`GET /api/house` returns the public relationship graph. `/internal-topology` remains as a compatibility alias, and the frontend compatibility route redirects to `/house`.

The central Flowerpress node uses the active favicon and owner-editable date/description from site settings. Every ordinary public project, group, exhibition, media object, and safe public asset is connected into the central graph either directly or through its semantic relationships. Edge types include containment, authored relationships, grouping, exhibition membership, and stable/route-based Markdown references.

Articles render as a circle inside a circle, Collections as empty circles, and Exhibitions as `ⓘ`. Clicking any ordinary node, Artifact, or Artifact satellite opens a larger stationary card. Its connector follows the moving node while the card remains in place. Cards place the colored node/project label first, followed by a larger linked and underlined node name above the dashed divider. They may also contain date, description, an unframed preview, owner comment, and immediate associations.

Artifacts deliberately remain outside the central graph. Artifact hosts orbit the main graph slowly on deterministic ellipses and use one of `ꕤ`, `ꕥ`, `𖧷`, `𖤓`, or `✴︎`. Their attached media orbit the host slightly faster on smaller ellipses and use one of `𖦹`, `☐`, `☺`, `☾`, or `⊹`. The layout uses stable deterministic coordinates, collision relaxation, light ambient drift, pan, and zoom. The graph canvas has a dotted boundary and a return control below it.

Authenticated owners receive a House-only dashboard. It lists every generated node card and allows per-node display-title/date/description overrides, visitor-facing comments, a card-only immediate-associations toggle, and per-edge graph visibility controls. Hiding the immediate-associations section does not alter graph structure. These settings are stored independently of project content and are applied to public House responses.

Every visible textual occurrence of the word `house` outside controls, code, existing links, and SVG is styled baby blue, underlined, and linked to `/house`. The route applies `noindex, nofollow, noarchive`. Protected project titles, media, filenames, and metadata are excluded from the graph.

## Garden

The garden was restored to its earlier browser-local implementation. No owner-only SQLite synchronization or separate garden/laboratory/herbarium navigation was retained in this revision.

## Orbital renderer architecture

House now separates its animated SVG runtime from the owner dashboard. `HouseGraph.vue` owns animation time, trails, depth ordering, zoom, pan, selection, and draggable cards. `HouseDashboard.vue` owns stable native form controls and emits live configuration drafts through `HouseView.vue`. Dashboard controls therefore remain interactive while the graph continues to animate.

Satellite controls are nested under their containing system. A single Artifact board exposes only that Artifact's satellites; a binary-system board exposes the collective satellites of both members. Every satellite can offset its local barycenter horizontally and vertically relative to either its host Artifact or the shared binary barycenter.

Binary systems may be named. Their authored name is mirrored onto both member settings and appears on the binary-system node card. Global orbital configuration supplies playback, trail, depth, Artifact reset, and satellite reset values, but path visibility remains a per-Artifact, per-binary-system, or per-satellite choice.
