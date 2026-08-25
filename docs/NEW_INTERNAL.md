> **Historical note:** This document records earlier implementation milestones. `new-internal.7` removes runtime compatibility behavior described here. Current canonical behavior is defined in `docs/CANONICAL_CUTOVER.md` and `docs/ARCHITECTURE.md`.

# `new-internal` first pass

This branch introduces Flowerpress's canonical resource layer without changing the public navigation or replacing the existing Project/Article/Exhibition routes.

## What changed

- Projects, Articles, Artifacts, Exhibitions, and Photographs now receive stable `resource_id` values.
- A canonical resource registry records semantic kind separately from the table/state object that currently stores the resource.
- Existing Project relationship fields (`parent`, `previous`, `next`, `related`) are projected into typed `resource_relationships` while remaining the compatibility authoring surface.
- Exhibition curation and sequence data are projected into ordered `resource_memberships`, including contextual image/caption metadata.
- Projects expose a `presentation_profile` independently of their existing `type`. Existing layouts are mapped automatically and still render exactly as before.
- Image media can be promoted to a first-class Photograph resource without copying or replacing the underlying MediaAsset.
- Photograph-backed media is treated as in use and cannot be deleted until the Photograph resource is removed.
- Content export format 8 preserves resources, relationships, memberships, photographs, resource IDs, and presentation profiles. Older exports remain accepted and are backfilled during restore.

## Compatibility model

The first pass deliberately keeps the existing domain fields authoritative for visitor behavior. The ontology is additive:

```text
existing Project fields
        |
        +--> canonical Resource
        +--> managed ResourceRelationship rows
        +--> PresentationProfile metadata

existing Exhibition items
        |
        +--> canonical Resource
        +--> ordered ResourceMembership rows

MediaAsset
        |
        +--> optional Photograph resource
```

This lets subsequent work migrate individual subsystems to the canonical layer without a destructive schema or route rewrite.

## Admin/API additions

- `GET /api/account/resources` returns the canonical registry, relationships, memberships, and photographs for owner inspection.
- `GET /api/photographs` lists authored Photograph resources.
- `POST /api/media/{id}/photograph` promotes image media to a Photograph.
- `PUT /api/photographs/{id}` edits canonical Photograph metadata.
- `DELETE /api/photographs/{id}` removes the Photograph identity while retaining the media file.

The Media Library also exposes Create Photograph / Remove Photograph controls on image cards.

## Intentionally deferred

- No public `/photos` index or Photograph visitor route.
- No migration of Collection Projects into a separate Collection resource yet.
- No visitor redesign.
- Relational SQLite persistence is deferred to the later `new-internal.2.5` storage milestone described below.
- No replacement of legacy relationship form controls yet; they synchronize into the new canonical layer.
- Lifecycle/visibility normalization remains a later migration.

The next internal pass can build Project composition around ResourceMembership, then decide which existing collection semantics should become reusable Collections versus Project presentation profiles.

---

# `new-internal.2` relationship foundation

The second internal pass makes the relationship layer usable as a canonical graph before Project composition is migrated onto ResourceMembership.

## Relationship identity and vocabulary

Relationship identity is now independent of sequence position. Reordering a related-resource list updates `position` without destroying and recreating the relationship record. ResourceMembership uses the same rule, which prepares ordered Project contents and Collections for the next composition pass.

Canonical relationship types are intentionally small:

```text
child_of
follows
precedes
related_to
references
documents
derived_from
companion_to
part_of
```

Legacy persisted names such as `previous`, `next`, `child-of`, and `related` are canonicalized during ontology reconciliation. `related_to` and `companion_to` are treated as symmetric when validating manually authored duplicate edges.

## Managed and manual relationships

Flowerpress now distinguishes compatibility-managed edges from manually authored canonical edges.

```text
Project relationship fields -> managed_by: project_fields
Project Markdown links      -> managed_by: project_markdown
Manual ontology edge        -> managed_by: ""
```

Managed edges keep their stable relationship IDs while their source fields remain the authoring surface. Generic relationship CRUD cannot mutate or delete a managed edge; the originating Project field or Markdown content must be edited instead.

Owner-only canonical relationship endpoints are available at:

- `POST /api/account/resource-relationships`
- `PUT /api/account/resource-relationships/{id}`
- `DELETE /api/account/resource-relationships/{id}`

`GET /api/account/resources` also reports the supported relationship vocabulary.

## Markdown references and backlinks

Internal Project links are projected into `references` relationships. Flowerpress recognizes its existing internal-link forms, including `[[project:...]]`, `/project-id/...`, `/projects/...`, and `/articles/...` references.

Backlinks now consume the canonical relationship graph rather than independently rescanning Project fields and Markdown. Owner/review views can inspect the current graph; visitor backlinks use the published relationship projection and omit draft-only source Projects.

## House graph

`/house` now consumes canonical semantic relationships instead of rebuilding Project relationship fields and Markdown references inside the topology renderer. House-specific coordinates, orbital behavior, trails, visibility, and legacy node IDs remain presentation metadata and are not moved into the core relationship model.

The relationship graph has two deliberate views:

```text
ResourceRelationships()
    current authoring graph
    includes working-copy Project relationships

PublicResourceRelationships()
    visitor projection
    re-derives managed Project edges from PublishedCopy()
```

This prevents relationship edits in an unpublished working copy from appearing in `/house` or public backlinks before the Project is republished.

## Project composition

`new-internal.2` now also uses canonical `ResourceMembership` rows for authored Project contents. These memberships are managed by `project_contents`, use the `project_content` role, and retain stable membership IDs when their sequence changes. The Project itself no longer needs subtype-specific fields to identify authored Photograph or Resource members.

```text
Project Resource
    |
    +-- project_content [01] -> Photograph Resource
    +-- project_content [02] -> Photograph Resource
    +-- project_content [03] -> Project/Article/Artifact Resource
```

The distinction from legacy attachments is deliberate:

- `Project.Images` and `Project.Assets` remain supporting media/files.
- `project_content` memberships identify authored resources that constitute the work.
- A Photograph continues to own only authored identity/metadata and references its MediaAsset for the underlying file.

Project create/update APIs accept an ordered `resource_contents` payload. The Project editor exposes this as a Contents section with sequencing controls and a resource picker. Duplication reuses the same canonical content resources rather than cloning Photograph identities. Project revisions capture and restore the content sequence alongside the Project snapshot.

### Publication boundary

Canonical Project contents follow the same working-copy boundary as the relationship graph. Current memberships describe the owner/review copy; a published Project snapshot stores its own `ContentMemberships` sequence. Public Project responses, public contact sheets, and other visitor surfaces therefore continue to see the last published sequence until the working copy is published.

### Photographic presentation compatibility

Collection Projects are not destructively migrated. Existing Collection images remain valid and continue to render as before. When a photographic Project has authored Photograph contents, those resources become the image sequence for slideshow, vertical, grid, contact-sheet, and interspersed presentations. If no Photograph contents exist, Flowerpress falls back to the legacy Project image sequence.

A Collection-style Project can now publish with Photograph contents alone; it no longer needs a placeholder Markdown body or duplicate legacy image attachment. Contact-sheet generation follows the same authored-Photograph-first, legacy-image-fallback rule.

Presentation profile remains independent from resource identity. This pass allows the visitor renderer to recognize photographic presentation profiles directly, while the existing `Collection` type and `collection_view` field remain compatibility authoring controls.

## Still compatibility-backed

Exhibition membership remains projected from the existing Exhibition curation model. The old Project relationship fields remain present in forms and exports. The legacy `Collection` Project type remains a compatibility presentation concept alongside the new, separate resource-management Collection, and non-Photograph Project-content resources currently have canonical membership/API representation without a dedicated visitor renderer. Supporting Project media also remains in the existing image/asset fields rather than becoming ResourceMembership rows.

## Next composition step

Reusable resource Collections are now normalized as owner-side working sets. Additional Project-content visitor renderers can be broadened later without changing the membership identity model; publication lifecycle/visibility normalization is the next major internal axis.

---

# `new-internal.2` resource Collections

The composition phase now includes a first-class Collection resource for owner-side resource management. This is deliberately different from the legacy `Collection` Project type.

```text
Project contents
    constitutive membership
    "these resources make up this work"

Collection members
    associative membership
    "I want these resources grouped together"

Exhibition items
    curatorial membership
    "I am presenting these resources in this context"
```

## Owner-first Collection model

A Collection is a canonical Resource with its own immutable `resource_id`, lightweight title/description metadata, an optional internal purpose, and an active/archive lifecycle. It does not have a public route, publication status, slug, review link, or visitor index in this pass.

Supported optional purposes are:

```text
working_set
selection
reference
archive
```

These values are organizational hints only. They do not alter member identity or publication behavior.

Collection membership uses the existing `ResourceMembership` infrastructure with the `collection_member` role. Position remains stable and reorderable, but ordering is contextual rather than a claim that the Collection is an authored sequence. Nested Collections are intentionally rejected in this first pass.

Collections can group canonical Projects, Articles, Artifacts, Photographs, and Exhibitions. Removing a Collection never removes its members. Removing a member Resource cleans up its Collection membership through the normal canonical-resource cleanup path.

## Owner workspace and reuse

`/account/collections` is the Collection-management surface. It supports:

- create/edit/delete;
- active/archive lifecycle;
- optional purpose and internal description;
- canonical resource picker;
- ordered member management;
- direct links back to member authoring surfaces.

Collections also act as reusable working sets elsewhere:

- Project Contents can bulk-add compatible canonical resources from a Collection;
- Exhibition curation can bulk-add member Projects from a Collection before individual images are selected.

These actions reuse the same Resources. They do not copy, move, or re-parent the original work.

## Legacy Collection Projects

No legacy `Project.Type == Collection` records are converted into resource-management Collections. Those Projects remain authored bodies of work and retain their existing routes and photographic presentation behavior. The shared name is currently a compatibility artifact; the two concepts now have separate internal semantics.

## Archive format

At the Collection milestone, content export advanced to format version 9. Version 9 added Collection records while retaining canonical ResourceMembership rows. `new-internal.4` advances the current archive format to version 10 with ontology integrity metadata; version 9 and older archives remain supported through the compatibility restore path.

## Deferred

Public Collection routes and publication settings remain intentionally deferred. The purpose of this pass is to prove Collections as internal archival/curatorial working sets before exposing another visitor-facing content surface.


---

# `new-internal.2.5` relational SQLite

The persistence layer now reflects the resource ontology introduced by `new-internal` instead of serializing the complete in-memory store into one SQLite payload.

## Schema boundary

Canonical graph data is fully relational:

```text
resources
    -> projects / exhibitions / photographs / collections

resource_relationships
    source_resource_id -> resources.id
    target_resource_id -> resources.id

resource_memberships
    container_resource_id -> resources.id
    member_resource_id    -> resources.id

photographs
    resource_id -> resources.id
    media_id    -> media_assets.id

collections
    resource_id -> resources.id
```

Indexes cover resource kind, Project slug/status/publish time, Exhibition slug/status, relationship source/target, membership container/member, Photograph media ownership, and Collection archive state.

Users and review links are also proper rows. Revisions, audit entries, House settings, listening history, transmissions, and contact-sheet presets each have dedicated tables instead of living inside a global state document.

## Transitional aggregate payloads

Projects, Exhibitions, and MediaAssets are wide aggregates with nested presentation structures that are still actively evolving. Their tables therefore expose stable/queryable columns for identity and state while retaining a `payload_json` column for the nested aggregate during this phase.

This is a staging boundary, not a return to the former blob model:

- there is no canonical whole-application payload;
- each Project/Exhibition/MediaAsset is independently keyed;
- the resource graph and composition layer never depend on opaque aggregate JSON;
- future schema migrations can split Project images/assets/publication snapshots independently.

Revision snapshots and House presentation configuration intentionally remain JSON payloads in dedicated rows because their internals are historical/presentation data rather than independently queried canonical entities.

## Migration behavior

Pre-`.2.5` SQLite databases are migrated automatically on first open. Flowerpress reads the old `app_state` payload once, performs its normal repair/ontology backfill, and writes relational state in one immediate transaction. The relational storage marker and schema migration version are committed only if the entire write succeeds.

The old `app_state` payload is kept byte-for-byte as a recovery source but is never updated after migration. Fresh `.2.5` databases leave `app_state` empty.

This behavior is covered by regression tests that verify:

- fresh relational databases do not write `app_state`;
- legacy payloads migrate once and remain untouched afterward;
- relational data survives close/reopen;
- canonical Project -> Photograph and Collection membership graphs round-trip through the tables.

## Write strategy

The Store API remains in-memory for this milestone to keep the persistence migration isolated from domain behavior. A mutation persists the current relational rows inside one SQLite transaction rather than replacing `app_state`. This preserves the previous atomic-save semantics while making the underlying data queryable and constrained.

A later performance/architecture pass can move high-traffic Store methods to incremental repository writes without another storage-format migration. `new-internal.3` can now build lifecycle/visibility queries directly on relational Project/publication state instead of first adding more fields to a serialized document.

---

# `new-internal.3` publication-state foundation

Publication is now modeled independently from resource identity and composition. Projects and Exhibitions carry a canonical `PublicationState`, persisted in the relational `resource_publication` table keyed by canonical `resource_id`.

```text
lifecycle
    draft | published | archived

visibility
    public | unlisted | private

availability
    online | offline      (used where the resource has a live/application surface)

schedule
    publish_at
    unpublish_at

history
    published_at
    archived_at
```

The legacy `Draft / Published / Unlisted / Scheduled / Archived` status is retained as a compatibility projection during the migration. It is no longer the intended long-term source of truth.

## Access semantics

Publication access is centralized around separate view/discovery decisions:

```text
published + public
    view: yes
    discover: yes

published + unlisted
    view: yes
    discover: no

published + private
    view: owner/reviewer only
    discover: no

archived
    view: owner/reviewer only
    discover: no
```

A valid private-review capability is an access grant, not another publication state. Owner and review views continue to use the working copy while ordinary visitors receive the published snapshot.

A published Project with unpublished edits now remains canonically `published`; `WorkingCopy` records synchronization state rather than demoting the resource back to `draft`. This removes the former conflation between "resource is published" and "current edits have been published."

## Scheduling

`publish_at` and `unpublish_at` are one-shot transition instructions on canonical publication state rather than standalone statuses. Access policy no longer simulates a state change from the current clock. Due transitions are persisted by `Store.ApplyScheduledPublicationTransitions`: a scheduled draft becomes `published` (and captures the current Project public snapshot), while a due unpublish becomes `archived`. The consumed schedule field is cleared and `published_at` / `archived_at` retain the durable transition history.

The server applies overdue transitions at startup, before request authorization, and from a periodic background worker. This keeps the SQLite rows authoritative even when no visitor happens to request the resource at the transition boundary. The legacy `Scheduled` label remains only as a compatibility projection for older clients.

## Owner UI

Project and Exhibition authoring expose lifecycle and visibility as separate controls. Project authoring also exposes publish/unpublish scheduling directly. Owner index filters and dashboard counts now derive from canonical `PublicationState`: Draft and Scheduled are distinguished by the presence of a future `publish_at`, while Unlisted and Private are visibility categories of published resources. Utility links emit `lifecycle`, `visibility`, and `scheduled` query parameters instead of creating new `?status=` links.

The current Project, Article, Exhibition, and bulk-edit authoring surfaces write lifecycle/visibility directly. `status` remains present in API/domain responses as a deprecated compatibility projection, and older clients may still submit it only when canonical publication fields are absent. Once a resource has canonical publication state, a conflicting legacy `status` value cannot overwrite lifecycle or visibility. The Project list API likewise accepts old `?status=` filters only by translating them to canonical filters before matching.

## SQLite migration

Database schema version 3 adds:

```text
resource_publication
    resource_id -> resources.id
    lifecycle
    visibility
    availability
    publish_at
    unpublish_at
    published_at
    archived_at
```

Existing `relational-v2` installations are recognized as relational stores, loaded normally, backfilled from their legacy status fields, and rewritten as `relational-v3` without returning to `app_state`. The upgrade is covered by a regression test that removes canonical publication rows from a v2-style Project and verifies automatic reconstruction on reopen.

## `.3` completion

The publication-state migration is now complete at the application boundary:

- Projects, Articles, Exhibitions, and bulk editing author lifecycle/visibility directly;
- review capabilities resolve through canonical `resource_id`, giving Projects (including Articles/Artifacts) and Exhibitions one access-policy boundary while retaining their compatible underlying review-link records;
- invalid, expired, or revoked explicit review tokens fail closed instead of falling back to ordinary public visibility;
- `Project.Status` / `Exhibition.Status` are compatibility projections only once canonical publication state exists;
- legacy status submissions are translated immediately at old-client boundaries and do not remain internal authority;
- duplication, revision restoration, Project contents, scheduling, dashboard/index filters, and visitor access decisions all use canonical publication semantics.

The physical `status` fields remain in payloads/rows for archive and client compatibility and can be removed in a later compatibility-breaking release without another behavioral migration.


---

# `new-internal.4` graph and archive integrity

`new-internal.4` is a stabilization pass over the resource ontology introduced in `.2`, relationalized in `.2.5`, and given canonical publication state in `.3`. It does not add another public content type. Its purpose is to make the graph, House renderer, archive boundary, and diagnostics agree on one canonical model.

## Canonical House identity

Authored House nodes now use canonical Resource IDs as their actual node identity:

```text
resource:project:<id>
resource:exhibition:<id>
resource:photograph:<id>
```

The historical `project:<id>` and `exhibition:<id>` vocabulary is retained only at compatibility boundaries. Existing stored House node settings, edge settings, orbit settings, binary companions, and stale owner-client writes are translated to canonical Resource IDs. Newly generated topology never emits the legacy resource-node identifiers.

Media/file satellites remain presentation identifiers because they are assets rather than authored Resources.

`/house` now consumes the canonical public relationship projection for semantic edges and the shared ResourceMembership layer for composition/curation edges. Project relationship fields are no longer interpreted directly by the House renderer. Project topology weight likewise derives from the canonical public relationship graph rather than `RelatedProjectIDs`.

First-class Photograph contents are now actual House resource nodes. A photographic Project therefore produces a canonical composition edge:

```text
Project Resource --contains--> Photograph Resource
```

rather than reducing the authored Photograph back to a generic image attachment. Exhibition membership likewise uses canonical ResourceMembership rows for Project-to-Exhibition topology.

## Ontology diagnostics

Archive Operations now exposes a dedicated ontology-integrity report alongside file/media health. The scanner reports canonical counts and detects, among other conditions:

- duplicate or missing canonical Resource identities;
- Resource/source kind mismatches;
- dangling or self-referential relationships;
- non-canonical relationship types;
- dangling, duplicate, or position-conflicting memberships;
- invalid membership roles;
- Collection nesting;
- Photographs whose backing MediaAsset is missing;
- published Project contents whose member Resource is missing;
- SQLite foreign-key violations.

Diagnostics return errors and warnings separately. A healthy ontology means there are no error-level graph or database-integrity violations; warnings can still identify duplicate/ambiguous organizational state that does not make the graph unreadable.

## Archive format v10

Content export is now format version 10. In addition to the logical resource data, the manifest contains an ontology-integrity summary:

```text
resource count
relationship count
membership count
photograph count
collection count
publication count
ontology SHA-256
```

The fingerprint is calculated over deterministically ordered canonical Resources, relationships, memberships, Photographs, Collections, and Project/Exhibition publication states. It is a logical archive fingerprint rather than a hash of the SQLite implementation.

A v10 restore preflights the manifest before creating a pre-restore database backup, writing archived uploads, or mutating application state. A mismatched fingerprint/count or an error-level ontology violation fails the restore. The Store validates again after normalization and then performs SQLite quick/foreign-key checks after the relational transaction is written.

Version 8 and 9 archives do not have the v10 fingerprint and remain accepted through the legacy compatibility path, while still being checked for graph-level errors that their ontology can represent. Pre-resource archive versions retain their existing migration behavior.

## Restore rollback boundary

`Store.RestoreContent` snapshots the current in-memory database before applying restored content. If post-normalization ontology validation or relational persistence fails, the working state is restored rather than leaving a partially adopted resource graph. Post-save SQLite verification is also part of the restore success condition.

The ZIP restore path validates the logical manifest before upload extraction, which prevents malformed/tampered ontology archives from changing file storage before the resource graph has been accepted.

## Transitional compatibility retained intentionally

This pass removes legacy House resource IDs as internal identity, but it does not remove compatibility input needed to restore older Flowerpress archives or accept stale owner clients. Similarly, Project relationship authoring fields remain accepted as authoring adapters while canonical relationship readers (`PublicResourceRelationships`, backlinks, House) consume the graph projection.

The `app_state` table remains only as the immutable migration source for pre-`.2.5` installations; it is still not written by normal relational persistence. Legacy publication `status` fields remain response/archive compatibility projections as documented in `.3` and do not regain internal authority.

---

# Photographic Project and Collection consolidation

The post-`new-internal.4` QA work removes the remaining ambiguity between legacy Collection Projects, the old freeform Project `group` field, and owner-side resource Collections.

`Collection` remains accepted as an archive/API compatibility spelling for old Project records, but normalization maps it to `Photographic`; it is no longer offered as a Project type. Existing legacy Project `group` strings are migrated into canonical resource Collections: Projects that shared the same case-insensitive group name become members of the same Collection, and the legacy string is cleared after migration. Collections remain owner-side relational working sets rather than visitor presentation types. They are accessible from **manage collections** on the dashboard and through Collection membership controls under a Project's **Connections** section.

Project composition is presented as separate concerns:

```text
Images
    supporting Media; Project images are authored as canonical Photographs by default

Authored Resources
    constitutive Photograph identity/order derived from those images

Connections
    semantic relationships, Artifacts, and associative Collection membership
```

Artifacts and resource Collections are rejected as constitutive Project contents by the Store. Collection membership is organizational and reusable; image spreads are contextual composition inside a Project or Article and do not alter Collection membership or canonical Photograph identity.

Photographic presentation is type-constrained rather than encoded as a Project type. Supported whole-project views are `slideshow`, `contact_sheet`, `vertical`, `grid`, and `field`. New Photographic Projects default to Slideshow. Legacy `sequence` presentation inputs normalize to Slideshow, while legacy `spreads`, `essay`, and `interspersed` inputs normalize to the composition-aware Vertical reading so older archives remain valid.

The Project Images editor is the canonical image-management surface. Images are authored as Photographs by default; the source file remains Media and an existing Photograph identity is reused when possible rather than copying the underlying file.

## Photographic QA workflow refinement

- Folder/file image imports compute SHA-256 in the browser when available and reuse an existing canonical MediaAsset instead of re-uploading identical bytes. Project image sequencing retains distinct per-Project image records even when multiple records share one canonical Media path.
- Slideshow filmstrips hide native scrollbars and automatically center the currently selected frame; slideshow hover/focus does not paint the image stage black.
- The image itself is the focal-point editor. Larger image previews anchor image management, with quick/bulk tools for focal reset, title/alt helpers, filename titles, full-image inspection, removal/restoration, and Photograph authoring.
- Images → Organize combines ordering and composition. Ungrouped images remain ordinary sequence items. A spread is created only when the owner deliberately selects one or more images and groups them; spreads and their members can be reordered by drag/drop.
- Spread prose is opt-in per spread. A spread may therefore be purely visual or carry contextual essay/prose without modifying canonical Photograph metadata.
- Composition-aware Vertical and Field readings honor explicit spreads while preserving the underlying image order. Field gives images substantially more visual scale than the earlier thumbnail-like implementation.
- Project forms include a live visitor-style preview studio, following the Article preview model, with real-time photographic presentation switching and text editing.
- Author-entered line breaks are preserved in Markdown rendering; additional intentional blank lines render as explicit vertical space instead of collapsing.
- Mutating operations use a lightweight loading flash: a centered spinning `𖧷` on white. Ordinary route navigation does not flash.

## Article image composition

Articles no longer expose a standalone image-upload workflow. The Article form shows an **images in use** readout, while image insertion opens a Media Library picker that can also upload a new Media asset when needed.

The Markdown editor exposes **insert spread**. An Article spread is contextual to the Article, may contain at most three images, and is emitted as a bounded block:

```text
::: start-spread
::: image <image-id-1>
::: image <image-id-2>
::: image <image-id-3>
::: end-spread
```

The renderer resolves those image IDs against the Article's image media. The older `::: spread <spread-id>` directive remains a compatibility input for existing content, but new authoring uses the bounded block so an Article does not need a separate persistent spread registry.

## Collection versus composition semantics

```text
Collection
    associative, owner-side, reusable across resources
    “keep these resources together as a working set”

Project contents
    constitutive
    “these authored resources make up this work”

Spread
    contextual image composition
    “present these images together here”

Connections
    semantic/resource relationships and Collection membership
```

Collections therefore replace the old freeform Project `group` field without becoming a new public grouping mechanism. Any future visitor-side sectioning should be an explicit index-presentation decision rather than an automatic consequence of Collection membership.

---

# Site identity and discovery operations

The site-level web-management pass is integrated into **Archive Operations** rather than exposed as another owner dashboard destination. Archive Operations now owns the site title/description, favicon replacement, fallback share image, site-wide search visibility, RSS enablement, additional `robots.txt` directives, generated discovery-file links, and discovery diagnostics.

Flowerpress emits `/robots.txt`, `/sitemap.xml`, `/feed.xml`, and `/site.webmanifest` from canonical publication state. The Go frontend boundary also injects route-aware canonical metadata, crawler directives, Open Graph/Twitter metadata, and JSON-LD before Vue loads, so link unfurlers and crawlers do not depend on client-side title changes.

Projects and Articles retain collapsed **discovery / sharing** panels because those settings belong to the resource being authored. They may override search title/description, canonical URL, share title/description/image, or make a public resource more restrictive with `noindex`. Publication access remains authoritative: draft, private, unlisted, and password-gated resources cannot be promoted into indexing by a discovery override.

The Project and Article showcase editor remains a separate curation surface at `/account/site`. Its save operation carries forward the full site settings record so editing a showcase cannot erase site-level discovery configuration managed under Archive Operations.

# `new-internal.6.1-operational-hardening`

This pass completes the operational half of the relational SQLite migration. The `.2.5` schema made Flowerpress data relational, but ordinary Store mutations still persisted by deleting and reinserting the complete relational database. `.6.1` removes that write amplification from runtime paths.

## Incremental persistence

Ordinary mutations now use domain-specific `BEGIN IMMEDIATE` transactions. The primary paths include:

- users/profile/password state;
- Projects, canonical publication state, and Project revisions;
- MediaAssets and Photograph resources;
- Project contents, relationships, and Collection memberships;
- Collections;
- Exhibitions and review capabilities;
- Site Settings and About;
- House node/edge/orbit settings;
- listening/transmission state;
- revision-retention and contact-sheet support state.

The complete relational rebuild routine is now named `rebuildDatabaseLocked` to make its exceptional role explicit. It is reserved for startup migration/repair and archive restore/rollback, where replacing the complete logical state is intentional.

Runtime persistence failures reload the last committed SQLite state into the in-memory Store before returning the error. This prevents the former failure mode where memory could retain a mutation that SQLite rejected.

Nested Project/Media presentation data can remain in per-row `payload_json`; incremental persistence changes only the affected keyed row rather than remarshal/rewrite unrelated objects.

## Operational test harness

HTTP tests that are not testing authentication no longer create owners through the real registration route. They seed a test-only owner and signed session directly. Authentication-specific registration/recovery tests still exercise the production PBKDF2-SHA256 path at its real 600,000-iteration cost. Production password hashing behavior is unchanged.

On the implementation environment, `go test ./internal/httpapi -count=1` moved from about 22.4 seconds of package test time to about 6.5 seconds. The wall-clock invocation moved from about 24.6 seconds to about 8.0 seconds.

A synthetic benchmark with 500 MediaAsset rows and repeated edits to one asset measured approximately:

- pre-hardening whole-database persistence: 7.26 ms/update;
- incremental single-asset persistence: 0.92 ms/update.

That is roughly a 7.9x improvement for the isolated mutation, with the advantage growing as unrelated site state grows.

## Regression boundary

`TestOperationalMutationsUseIncrementalPersistence` records the full-rebuild counter after opening a database, exercises representative user/settings/listening/Exhibition/Project/Media/Photograph/Collection mutations, and asserts that the counter does not move. It then closes and reopens SQLite and verifies the incrementally written state round-trips correctly.
