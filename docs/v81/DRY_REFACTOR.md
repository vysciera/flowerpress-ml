# DRY refactor map

This pass consolidates repeated Flowerpress mechanics while deliberately leaving resource identity and visual layouts independent.

## Shared frontend form layer

`frontend/src/components/forms/`

- `EditorPanel.vue` owns the numbered/collapsible editor-panel shell.
- `ReviewLinksPanel.vue` owns private review-link creation, expiry, copy, refresh, and revocation for Projects, Articles, and Exhibitions.
- `RelationshipsPanel.vue` owns parent/previous/next/related project controls.
- `RevisionHistoryPanel.vue` owns revision-list presentation while callers retain resource-specific diff/restore behavior.
- `ArticleImageFields.vue` owns repeated Article image metadata/layout fields.
- `AssetMetadataFields.vue` owns repeated Project file/audio metadata and presentation fields.

`frontend/src/composables/`

- `useFormSections.js` provides shared collapse state/toggling.
- `useProjectRevisions.js` provides shared project revision loading.
- `useUnsavedGuard.js` provides shared unsaved-change navigation protection without letting an unmounting editor clear a newer editor's guard.

Resource views still own loading, validation, payload serialization, and save behavior. Exhibition curation/sequence and the Project distraction-free content editor remain local because their behavior is intentionally resource-specific.

## Shared resource presentation rules

`frontend/src/lib/resources.js` is the frontend source of truth for Project/Application type and status values, Application launch eligibility, and Application URL scheme parsing/serialization.

`ProjectResourceActions.vue` renders actions computed by those rules. Every Projects index layout still has independent markup, but an action-policy change such as “offline Applications do not launch” is now made once.

## Shared formatting/media primitives

`frontend/src/lib/format.js` centralizes formatting that previously had byte-for-byte duplicates, including project file sizes and revision changed-field labels.

Existing shared components such as `MarkdownEditor`, `ImageOrganizer`, `ImageLightbox`, and the existing `lib/api.js` client remain authoritative rather than being wrapped in redundant abstractions.

## Backend policy consolidation

`backend/internal/store/resource_rules.go` centralizes canonical Project type, Project status, and Application status validation. It also owns password-locked public-project redaction so sensitive body/image/Application launch fields cannot be forgotten by individual HTTP handlers.

The existing Project lifecycle methods (`IsListed`, `IsPubliclyReadable`, published snapshots/working copies) remain in place. Project, Article, Exhibition, and other models were intentionally not collapsed into a generic Resource model.

## Deliberately not generalized

- Projects index visual layouts remain independent.
- Project, Article, and Exhibition payload/save logic remains resource-specific.
- Exhibition curation/sequence semantics remain Exhibition-specific while continuing to reuse `ImageOrganizer`.
- Project distraction-free writing behavior remains local.
- Account, health, login, setup, and site-settings forms are not forced through the content-editor panel system simply because they contain `<form>` elements.

The rule for future work is to share policy and mechanics when two resources must behave identically, while keeping presentation and domain-specific behavior local.
