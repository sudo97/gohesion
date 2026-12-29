# Measurements

| | |
|---|---|
| gohesion commit | the commit that contains this file. Compared with `361618b8aff9f821963cbb5afe72efc610eeb460`, only the Svelte frontend differs; experiments B and D were measured at that commit, and neither they nor D2 use it |
| Go | go1.26.3 darwin/arm64 |
| GHC (experiment C) | 9.10.3 |
| Machine | Apple M4, 10 cores |

## Rerunning

From the repository root:

```sh
./paper/results/setup.sh                    # clones the projects at pinned commits, builds gohesion
go run ./paper/results/experiment-a         # about 10 minutes on 8 cores; -quick takes about 8
go run ./paper/results/experiment-b         # about 11 minutes
go run ./paper/results/experiment-c         # needs ghc
go run ./paper/results/experiment-d         # needs node
go run ./paper/results/experiment-d2        # needs node
go run ./paper/results/experiment-e         # after experiment A
```

Each script writes its raw output to `raw/` and prints the tables below. Everything is deterministic except the run times in `raw/b-timings.json`. For a project near the 10-minute limit of experiment B, a slower machine can also change which `-max-cut` is used. `-tables` (A and B) prints the tables from `raw/` without measuring.

## Definitions

- **n**: nodes in the module's graph. For Svelte these are the component's runtime declarations and named snippets, without imports and types. For TypeScript, imports count as nodes. For Haskell, imports count, and so does every outside name the module mentions (`external` nodes).
- **C** = Σ (s_i / n)², over islands of size s_i. **normalizedCohesion** = (C − 1/n) / (1 − 1/n).
- **Trivial**: n = 0 or n = 1. Trivial modules have no normalizedCohesion and are excluded from every mean, median and percentage unless stated otherwise.
- **Tail**: non-trivial modules with C < 1.
- **Weak cut**: removing at most `-max-cut` edges splits one island into exactly two parts of at least `-min-cluster` = 3 nodes each. All counts are for the module graph, not for the graphs inside classes.

## Read this first: known measurement errors

Two errors of the first measurement are fixed in the Svelte frontend, with tests: legacy `$:` statements were ignored (447 of the 965 Open WebUI components use them), and some template syntax was not parsed (49 Immich and 3 Open WebUI components). The changes are described under Experiment A. The following remain.

1. **Svelte: `$store` in a script is not linked to `store`.** In a template, `{$i18n.t('Save')}` counts as a use of `const i18n = getContext('i18n')`. In a script, in `$:` statements and in `$derived` alike, `$i18n` is an unknown name and adds no edge. This concerns 333 Open WebUI components (`i18n` is the only such store in 267 of them) and 13 Immich components. The scores therefore understate cohesion. As an estimate, replacing `$name` by `name` in the scripts for every store the component declares changes the results as follows; node counts stay the same.

   | Project | Tail (C < 1) | Mean C | Mean normalizedCohesion |
   |---|---|---|---|
   | immich | 62, would be 52 | 0.9404, would be 0.9467 | 0.9235, would be 0.9304 |
   | open-webui | 156, would be 107 | 0.9658, would be 0.9759 | 0.9549, would be 0.9672 |

2. **Some syntax is not parsed.** gohesion analyses a file even when its grammar fails on part of it, so declarations or edges can be missing. Affected: 10 Svelte components (listed under Experiment A), 30 TypeORM files and 4 zod files. In TypeORM 28 of the 30 files parse without errors with the plain TypeScript grammar; gohesion uses the TSX grammar for `.ts` files, which rejects casts such as `<ColumnType>value`.
3. **Haskell and TypeScript scores are not comparable** with each other, because of the `external` nodes. The table with own declarations only shows how much of n is outside names.

## Experiment A: open-source Svelte

| Project | Commit | Files |
|---|---|---|
| immich-app/immich | `9fb8ce76f51f86d7d84e876dc7628e8fc3f00278` (2026-12-26) | `web/src/**/*.svelte` |
| open-webui/open-webui | `8f8ff29b4c6e869049ccc915b2d73ab5ff3f03d4` (2026-12-18) | `src/**/*.svelte` |

Excluded: `__test__`, `test`, `stories` and similar directories, `*.test.*`, `*.spec.*`, `*.stories.*`, `TestWrapper.svelte`, `node_modules`. In Immich this removes 3 files inside `web/src`. No file contains a generated-code marker. Parameters: `-max-cut 2 -min-cluster 3`. Open WebUI's count includes 215 icon components.

### Svelte syntax handled since the first measurement

- `$: x = expr` makes x a node, unless it is declared elsewhere, and links it to every declaration that `expr` references. The graph is the one `let x = $derived(expr)` gives. Destructuring targets work the same way.
- `$: { … }`, `$: call(…)`, `$: if (…) …` and all other forms add no node and link the declarations they reference to each other, as `$effect` does.
- `export let` props were nodes already; there is now a test for it.

The 52 components with parse errors contained four constructs. All are now supported, and no component of either project has markup that is not parsed.

| Construct | Files |
|---|---|
| `{@attach expr}` | 49 Immich |
| regex literal containing quotes, in `{@const}` | 1 Open WebUI (`HTMLToken.svelte`) |
| regex literal containing `\/` before its closing slash, in `{…}` | 1 Open WebUI (`Team.svelte`) |
| `as const` inside the collection of `{#each … as …}` | 1 Open WebUI (`AccessControl.svelte`) |

The regex and `as` fixes also touch 19 Open WebUI components whose markup had been accepted without an error, for example `{#each [ … ] as const as [value, label]}`.

Compared with the first measurement, C changed in 10 Immich and 248 Open WebUI components, and n changed in 346 Open WebUI components. C fell in one, `common/ExperimentalBadge.svelte`, whose two `$:` declarations are now nodes but are not linked to the `i18n` store they use (error 1).

**Still not parsed.** Ten components have a type in `<script>` that the TSX grammar rejects. The first measurement checked the markup only and did not report them. To see the effect, `import('…').` was removed from each file, after which all ten parse: nine keep the same n and C, and `MachineMenu.svelte` goes from n = 52 and C = 0.9253 to n = 51 and C = 0.9616.

| Construct | Files |
|---|---|
| `import('…').Type<…>` | 4 Immich (`SingleGridRow.svelte`, `Map.svelte`, `FormatMessage.svelte`, `PeopleInfiniteScroll.svelte`), 1 Open WebUI (`MachineMenu.svelte`) |
| `import('…').Type[]` | 5 Open WebUI (`EditGroupModal.svelte`, `General.svelte`, `InheritedMembers.svelte`, `RichTextInput.svelte`, `NoteHistory.svelte`) |

### All components

| Measure | immich | open-webui | total |
|---|---|---|---|
| components | 409 | 965 | 1374 |
| trivial, n = 0 | 23 | 62 | 85 |
| trivial, n = 1 | 26 | 31 | 57 |
| non-trivial | 360 | 872 | 1232 |
| non-trivial with one island | 298 of 360 (82.8%) | 716 of 872 (82.1%) | 1014 of 1232 (82.3%) |
| mean C (non-trivial) | 0.9404 | 0.9658 | 0.9584 |
| mean normalizedCohesion (non-trivial) | 0.9235 | 0.9549 | 0.9457 |
| one island, 2–5 declarations | 123 of 140 (87.9%) | 306 of 334 (91.6%) | 429 of 474 (90.5%) |
| one island, ≥15 declarations | 50 of 64 (78.1%) | 231 of 325 (71.1%) | 281 of 389 (72.2%) |
| tail (C < 1) | 62 | 156 | 218 |
| tail: median normalizedCohesion | 0.6111 | 0.8573 | 0.8182 |
| tail: normalizedCohesion < 0.5 | 25 | 18 | 43 |
| tail: at least one isolated declaration | 58 | 150 | 208 |
| tail: no pair of declarations used together | 7 | 12 | 19 |
| ≥10 declarations | 115 | 444 | 559 |
| ≥10 declarations: C < 1 | 25 | 114 | 139 |
| ≥10 declarations: normalizedCohesion < 0.5 | 3 | 2 | 5 |
| with a weak cut | 30 | 41 | 71 |
| weak cut: of those, C = 1 | 21 | 29 | 50 |
| weak cut: only single-edge cuts | 9 | 13 | 22 |
| weak cut: at least one two-edge cut | 21 | 28 | 49 |
| median n, components with a cut | 12 | 27 | 17 |
| median n, C = 1 and no cut (non-trivial) | 6 | 8 | 7 |

### Only components without syntax errors

This leaves out the ten components listed above.

| Measure | immich | open-webui | total |
|---|---|---|---|
| components | 405 | 959 | 1364 |
| trivial, n = 0 | 23 | 62 | 85 |
| trivial, n = 1 | 26 | 31 | 57 |
| non-trivial | 356 | 866 | 1222 |
| non-trivial with one island | 295 of 356 (82.9%) | 712 of 866 (82.2%) | 1007 of 1222 (82.4%) |
| mean C (non-trivial) | 0.9398 | 0.9657 | 0.9582 |
| mean normalizedCohesion (non-trivial) | 0.9228 | 0.9547 | 0.9454 |
| one island, 2–5 declarations | 123 of 140 (87.9%) | 306 of 334 (91.6%) | 429 of 474 (90.5%) |
| one island, ≥15 declarations | 50 of 63 (79.4%) | 229 of 321 (71.3%) | 279 of 384 (72.7%) |
| tail (C < 1) | 61 | 154 | 215 |
| tail: median normalizedCohesion | 0.6111 | 0.8571 | 0.8182 |
| tail: normalizedCohesion < 0.5 | 25 | 18 | 43 |
| tail: at least one isolated declaration | 57 | 148 | 205 |
| tail: no pair of declarations used together | 7 | 12 | 19 |
| ≥10 declarations | 113 | 439 | 552 |
| ≥10 declarations: C < 1 | 24 | 112 | 136 |
| ≥10 declarations: normalizedCohesion < 0.5 | 3 | 2 | 5 |
| with a weak cut | 29 | 40 | 69 |
| weak cut: of those, C = 1 | 21 | 29 | 50 |
| weak cut: only single-edge cuts | 8 | 13 | 21 |
| weak cut: at least one two-edge cut | 21 | 27 | 48 |
| median n, components with a cut | 12 | 27 | 16 |
| median n, C = 1 and no cut (non-trivial) | 6 | 8 | 7 |

### 10 lowest normalizedCohesion (ties: more declarations first, then path)

| # | Component | n | Islands | C | normalizedCohesion |
|---|---|---|---|---|---|
| 1 | immich: `web/src/routes/(user)/workflows/[workflowId]/WorkflowStepDragImage.svelte` | 4 | 4 | 0.2500 | 0.0000 |
| 2 | immich: `web/src/routes/(user)/places/PlacesControls.svelte` | 3 | 3 | 0.3333 | 0.0000 |
| 3 | immich: `web/src/routes/maintenance/RestoreFlowIntro.svelte` | 3 | 3 | 0.3333 | 0.0000 |
| 4 | immich: `web/src/routes/maintenance/RestoreFlowSelectBackup.svelte` | 3 | 3 | 0.3333 | 0.0000 |
| 5 | immich: `web/src/routes/DownloadPanel.svelte` | 2 | 2 | 0.5000 | 0.0000 |
| 6 | immich: `web/src/routes/admin/users/[id]/FeatureSetting.svelte` | 2 | 2 | 0.5000 | 0.0000 |
| 7 | immich: `web/src/routes/auth/onboarding/OnboardingBackup.svelte` | 2 | 2 | 0.5000 | 0.0000 |
| 8 | open-webui: `src/lib/components/automations/AutomationsLayout.svelte` | 2 | 2 | 0.5000 | 0.0000 |
| 9 | open-webui: `src/lib/components/icons/ArrowTurnDownRight.svelte` | 2 | 2 | 0.5000 | 0.0000 |
| 10 | open-webui: `src/lib/components/icons/Bars3BottomLeft.svelte` | 2 | 2 | 0.5000 | 0.0000 |

### Illustrative cases

All four are from Immich (AGPL-3.0). They were checked again after the Svelte changes, and their numbers did not change. None has syntax that is not parsed. Paths are relative to `web/src/routes/(user)/`.

**1. A weak cut in a component with C = 1.** `DragAndDropUploadOverlay.svelte`: n = 23, 1 island, C = 1.0000, normalizedCohesion = 1.0000. Four cuts: 17/6, 12/11 and 3/20 with one edge, 13/10 with two edges.

The 17/6 cut removes one edge, `handleDataTransfer` → `getAllFilesFromTransferEntries`. The six declarations behind it walk a dropped directory tree and return a flat list of files. They use no component state, so they could move to a utility module while the drag-and-drop handling stays.

```svelte
    const directoryFiles = await getAllFilesFromTransferEntries(entries);
    return handleFiles([...files, ...directoryFiles]);
  // …
  const getAllFilesFromTransferEntries = async (transferEntries: FileSystemEntry[]): Promise<File[]> => {
    const allFiles: File[] = [];
    let entriesToCheckForSubDirectories = [...transferEntries];
    while (entriesToCheckForSubDirectories.length > 0) {
      const currentEntry = entriesToCheckForSubDirectories.pop();

      if (isFileSystemDirectoryEntry(currentEntry)) {
        entriesToCheckForSubDirectories = entriesToCheckForSubDirectories.concat(
          await getContentsFromFileSystemDirectoryEntry(currentEntry),
        );
      } else if (isFileSystemFileEntry(currentEntry)) {
        allFiles.push(await getFileFromFileSystemEntry(currentEntry));
```

**2. A two-edge cut.** `photos/[[assetId=id]]/+page.svelte`: n = 12, 1 island, C = 1.0000, normalizedCohesion = 1.0000. One cut, 8/4, through `handleLink` → `timelineManager` and `handleUnlink` → `timelineManager`.

The smaller side is the "link live photo" action: `selectedAssets`, `isLinkActionAvailable`, `handleLink` and `handleUnlink`. The larger side is the page's timeline and memory lane. The action touches the rest only by updating the timeline, once for linking and once for unlinking, so neither edge alone is a cut.

```svelte
  let selectedAssets = $derived(assetMultiSelectManager.assets);
  let isLinkActionAvailable = $derived.by(() => {
  // …
  });

  const handleLink: OnLink = ({ still, motion }) => {
    timelineManager.removeAssets([motion.id]);
    timelineManager.upsertAssets([still]);
  };

  const handleUnlink: OnUnlink = ({ still, motion }) => {
    timelineManager.upsertAssets([motion]);
    timelineManager.upsertAssets([still]);
  };
```

**3. Low cohesion that looks like a real problem.** `albums/AlbumsControls.svelte`: n = 15, 5 islands (9, 3, 1, 1, 1), C = 0.4133, normalizedCohesion = 0.3714.

The component is a toolbar of independent controls: sort and group (9 declarations), filter (3), list/cover toggle, search text, and expand/collapse. Sort and group are themselves joined only through the helper `flipOrdering`, which gohesion reports as two weak cuts of 5/4. All controls except search do share the imported store `$albumViewSettings`, but imports are not nodes in the Svelte graph; the split is into features, each of which could be its own component.

```svelte
  const flipOrdering = (ordering: string) => {
    return ordering === SortOrder.Asc ? SortOrder.Desc : SortOrder.Asc;
  };
  // …
  const handleChangeAlbumFilter = (filter: string, defaultFilter: AlbumFilter) => {
    $albumViewSettings.filter =
      Object.keys(albumFilterNames).find((key) => albumFilterNames[key as AlbumFilter] === filter) ?? defaultFilter;
  };
  // …
  const handleChangeListMode = () => {
    $albumViewSettings.view =
      $albumViewSettings.view === AlbumViewMode.Cover ? AlbumViewMode.List : AlbumViewMode.Cover;
  };
```

**4. Low cohesion that is harmless.** `workflows/[workflowId]/WorkflowStepDragImage.svelte`: n = 4, 4 islands, C = 0.2500, normalizedCohesion = 0.0000.

A purely presentational component: four props, each rendered in its own place, and no logic. No expression or element uses two of them, so every prop is an island. There is nothing to split; the props belong together because they describe one card.

```svelte
  let { description, isFilter, label, stepNumber }: Props = $props();
  // …
    <div class="flex min-w-0 items-center gap-2">
      <span class="shrink-0 font-bold text-light-500">#{stepNumber}</span>
      <span class="truncate font-bold">{label}</span>
    </div>

    {#if description}
      <div class="mt-0.5 truncate text-xs/4 text-light-500">{description}</div>
    {/if}
  </div>
```

### How the CLI was run

Every component was analysed with the gohesion CLI, except the four with more than 3,000 edges: `chat/Chat.svelte` (8,175), `chat/FileNav.svelte` (7,235), `chat/MessageInput.svelte` (3,423) and `chat/Tabs.svelte` (3,227). The CLI tries every pair of edges, which would take hours for the largest. Their results come from `lab.PairSearch` (`lab/pairsearch.go`), which finds the same cuts with one linear bridge search per edge.

`lab.PairSearch` was checked against the CLI on all other components it supports: 408 in Immich and 959 in Open WebUI, 1,367 in total, with byte-identical JSON in every case. It does not support files that declare classes; those three components come from the CLI only.

The full run took 10 minutes on 8 parallel workers; the slowest component, `common/RichTextInput.svelte`, took 8 of them. `-quick` uses `lab.PairSearch` wherever it applies and writes identical files, but still takes about 8 minutes, because that component declares a class.

## Experiment B: seven libraries

| Project | Commit | Files |
|---|---|---|
| xmonad | `7d51cb02f257663a65ec8a48a14af98ba66a9f65` | `src` |
| aeson | `42190167dbe120578a06d67b13b4d96991b34e01` | `src` |
| megaparsec | `1ccb703fbc227f5bdbd3d4575a576af07ddf3a7e` | `Text` |
| ShellCheck | `919d37c4d77a7ce16cfc76ebdd781dd6e8081fa5` | `src` |
| zod | `77e72ec29ed70d87ac0a5a3b0b25b0ce3bc0e6c3` | `packages/zod/src` |
| RxJS | `54796b38a57e6309f9861e174737479bb3f63f61` | `packages/rxjs/src` |
| TypeORM | `5bdc67882dee5a02d975d5ed140c9c3f91661116` | `packages/typeorm/src` |

Excluded: `*.d.ts`, `*.test.*`, `*.spec.*`, and the directories `tests`, `__tests__` and `benchmarks`. Imports are counted. One directory-mode run per project, up to four projects at a time.

| Project | Modules | Trivial | C = 1 (non-trivial) | Mean C | Mean normalizedCohesion | Median n | With a weak cut | -max-cut | Run time |
|---|---|---|---|---|---|---|---|---|---|
| xmonad | 8 | 1 | 3 of 7 (42.9%) | 0.9108 | 0.9097 | 106.5 | 5 | 2 | 34.8 s |
| aeson | 32 | 1 | 8 of 31 (25.8%) | 0.8386 | 0.8263 | 34.5 | 9 | 1 | -max-cut 2 stopped at 10 min in `FromJSON.hs`; 1.9 s |
| megaparsec | 18 | 0 | 14 of 18 (77.8%) | 0.9637 | 0.9580 | 48 | 7 | 2 | 8.9 s |
| shellcheck | 28 | 0 | 8 of 28 (28.6%) | 0.8496 | 0.8393 | 77 | 13 | 1 | -max-cut 2 stopped at 10 min in `Analytics.hs`; 6.8 s |
| zod | 125 | 20 | 86 of 105 (81.9%) | 0.9413 | 0.9268 | 4 | 17 | 2 | 287.6 s |
| rxjs | 125 | 11 | 99 of 114 (86.8%) | 0.9475 | 0.9328 | 4 | 5 | 2 | 0.1 s |
| typeorm | 496 | 89 | 389 of 407 (95.6%) | 0.9784 | 0.9743 | 3 | 4 | 2 | 7.8 s |
| **Haskell** | 86 | 2 | 33 of 84 (39.3%) | 0.8751 | 0.8658 | 50.5 | 34 |  |  |
| **TypeScript** | 746 | 120 | 574 of 626 (91.7%) | 0.9665 | 0.9588 | 4 | 26 |  |  |

"Modules with a weak cut" for aeson and ShellCheck covers single-edge cuts only, so it is not comparable with the other rows. Median n includes trivial modules.

### Rechecked claims

Selected modules, with and without the nodes that are not the module's own declarations

| Module | Nodes counted | n | Islands | C | normalizedCohesion |
|---|---|---|---|---|---|
| `src/Data/Aeson/Internal/Prelude.hs` | all (38 imports, 0 external) | 38 | 38 | 0.0263 | 0.0000 |
| | without imports | 0 | 0 | 1.0000 | trivial |
| `src/ShellCheck/Data.hs` | all (2 imports, 6 external) | 27 | 15 | 0.1303 | 0.0969 |
| | without imports | 25 | 15 | 0.1392 | 0.1033 |
| | without imports and external names | 19 | 15 | 0.1080 | 0.0585 |
| `packages/zod/src/v4/core/util.ts` | all (5 imports, 0 external) | 173 | 64 | 0.1231 | 0.1180 |
| | without imports | 168 | 80 | 0.0499 | 0.0442 |
| `packages/zod/src/v4/core/regexes.ts` | all (1 imports, 0 external) | 71 | 50 | 0.0355 | 0.0217 |
| | without imports | 70 | 50 | 0.0359 | 0.0219 |

| Project | Median n | Median n, own declarations only | One island, own declarations only | Files with syntax errors |
|---|---|---|---|---|
| xmonad | 106.5 | 24 | 2 of 7 (28.6%) | 0 |
| aeson | 34.5 | 9 | 12 of 28 (42.9%) | 0 |
| megaparsec | 48 | 17.5 | 8 of 18 (44.4%) | 0 |
| shellcheck | 77 | 20.5 | 4 of 27 (14.8%) | 0 |
| zod | 4 | 1 | 19 of 43 (44.2%) | 4 |
| rxjs | 4 | 2 | 54 of 67 (80.6%) | 0 |
| typeorm | 3 | 1 | 29 of 38 (76.3%) | 30 |

haskell: raw C = 1, counting trivial modules too: 35 of 86 (40.7%).

typescript: raw C = 1, counting trivial modules too: 694 of 746 (93.0%).

- **zod.** 173 and 64 are right for `util.ts` with its 5 imports counted. `regexes.ts` has 71 nodes with its one import, 70 without, and 50 islands either way.
- **ShellCheck, 0.13 versus 19 declarations.** The two numbers describe different graphs. The score 0.1303 belongs to all 27 nodes: 19 declarations, 2 imports and 6 external names, in islands of 7, 5, 3 and twelve single nodes: (49 + 25 + 9 + 12) / 27² = 95/729 = 0.1303. The 19 own declarations also form 15 islands, but of sizes 5 and fourteen single nodes: (25 + 14) / 19² = 39/361 = 0.1080. That is the maximum possible for 19 nodes in 15 islands, so 0.13 cannot be the score of those 19 declarations.
- **aeson.** `Data.Aeson.Internal.Prelude` has 38 import nodes and no declarations of its own. Every import is isolated: C = 1/38 = 0.0263, normalizedCohesion = 0.0000. Without imports the module is empty, hence trivial.
- **TypeScript.** 746 files. C = 1 in 574 of 626 non-trivial files (91.7%), or 694 of 746 (93.0%) when trivial files are counted. Median n: TypeORM 3, zod 4, RxJS 4.
- **Haskell.** Median n per project ranges from 34.5 (aeson) to 106.5 (xmonad). C = 1 in 33 of 84 non-trivial modules (39.3%), or 35 of 86 (40.7%) when trivial modules are counted.

## Experiment C: article listings

Listing 3 (`Invoice.hs` and `InvoiceUtils.hs`) is the article's text. Listings 1 and 2 in `experiment-c/listings/` were reconstructed from their descriptions, not copied from the article. Replace them with the article's text before citing their numbers.

listings: Invoice and InvoiceUtils compile with GHC 9.10.3.

| Listing | Nodes counted | n | Islands | C | normalizedCohesion | Weak cuts |
|---|---|---|---|---|---|---|
| listing1.ts | all (CLI) | 5 | 2 | 0.5200 | 0.4000 | none |
| listing2.ts | all (CLI) | 6 | 1 | 1.0000 | 1.0000 | 3/3 via function shippingCost -> function addTax |
| InvoiceUtils.hs | all (CLI) | 11 | 1 | 1.0000 | 1.0000 | 8/3 via function dueDate -> import Invoice; 8/3 via function invoiceTotal -> import Invoice |
| InvoiceUtils.hs | without imports and external names | 4 | 4 | 0.2500 | 0.0000 | – |

- **Listing 1** and **listing 2** match the expectation.
- **Listing 3** matches the expectation: 1 island with imports, joined through the import `Invoice`, and 4 islands with C = 0.25 and normalizedCohesion = 0 without them. The 11 nodes with imports are the 4 functions, the import and 6 external names: the five record fields the functions use and `sum`.

## Experiment D: one package as one file

Package: zod `packages/zod/src/v4/core` (21 files, without tests), at the commit of experiment B.

**Merge.** `experiment-d/merge.mjs` uses the TypeScript 5.5.4 checker, so names are resolved, not matched as text.

1. The 21 files are concatenated in alphabetical order.
2. All 104 import statements, re-exports and export lists are dropped. The only import from outside the directory is the re-export of the locales in `index.ts`. `export` on a declaration stays.
3. All 2134 references to another file's declaration become plain references: `util.clone` and an imported `clone` both become the merged declaration's name.
4. 12 declarations are renamed to `name$file`: 6 because an earlier file declares the same name (`RawIssue (errors.ts)`, `_emoji (regexes.ts)`, `_null (regexes.ts)`, `_undefined (regexes.ts)`, `validateAsync (schemas.ts)`, `getTupleOptStart (schemas.ts)`), 4 because a local variable would capture a moved reference (`issue (util.ts)`, `clone (util.ts)`, `isObject (util.ts)`, `allowsEval (util.ts)`), and 2 because they would hide a global used elsewhere (`File (schemas.ts)`, `Omit (util.ts)`).

Type-checking the merged file reports no unresolved name and no type mismatch. It reports 12 "used before its declaration/assigned" errors, caused by the alphabetical order; order does not affect the graph.

| Version | Files | Non-trivial | Total n | Mean C | Mean normalizedCohesion | Files with one island |
|---|---|---|---|---|---|---|
| per file, with imports | 21 | 19 | 1522 | 0.8445 | 0.8375 | 8 |
| per file, without imports | 21 | 19 | 1398 | 0.7979 | 0.7889 | 8 |

| Version | n | Islands | C | normalizedCohesion |
|---|---|---|---|---|
| merged | 1398 | 56 | 0.8716 | 0.8716 |

Edges: 3929. Largest island: 1305. Islands of one declaration: 44.
Weak cuts in the merged file: 3 single-edge (CLI, -max-cut 1); 2 two-edge (lab.PairSeams).

| File | n with imports | Islands | C | normalizedCohesion | n without imports | Islands | C | normalizedCohesion |
|---|---|---|---|---|---|---|---|---|
| api.ts | 259 | 2 | 0.9923 | 0.9923 | 253 | 19 | 0.8273 | 0.8266 |
| checks.ts | 107 | 2 | 0.9815 | 0.9813 | 102 | 2 | 0.9806 | 0.9804 |
| compile.ts | 114 | 2 | 0.9826 | 0.9825 | 91 | 2 | 0.9783 | 0.9780 |
| core.ts | 25 | 5 | 0.7120 | 0.7000 | 20 | 7 | 0.3550 | 0.3211 |
| doc.ts | 2 | 1 | 1.0000 | 1.0000 | 2 | 1 | 1.0000 | 1.0000 |
| errors.ts | 55 | 3 | 0.8307 | 0.8276 | 49 | 3 | 0.8467 | 0.8435 |
| index.ts | 0 | 0 | 1.0000 | trivial | 0 | 0 | 1.0000 | trivial |
| json-schema-generator.ts | 15 | 1 | 1.0000 | 1.0000 | 3 | 1 | 1.0000 | 1.0000 |
| json-schema-processors.ts | 88 | 2 | 0.9775 | 0.9773 | 65 | 1 | 1.0000 | 1.0000 |
| json-schema.ts | 12 | 1 | 1.0000 | 1.0000 | 12 | 1 | 1.0000 | 1.0000 |
| memoizer.ts | 30 | 1 | 1.0000 | 1.0000 | 23 | 1 | 1.0000 | 1.0000 |
| parse.ts | 52 | 1 | 1.0000 | 1.0000 | 48 | 3 | 0.7118 | 0.7057 |
| regexes.ts | 71 | 50 | 0.0355 | 0.0217 | 70 | 50 | 0.0359 | 0.0219 |
| registries.ts | 14 | 3 | 0.7449 | 0.7253 | 12 | 3 | 0.7083 | 0.6818 |
| schemas.ts | 435 | 4 | 0.9863 | 0.9862 | 420 | 4 | 0.9858 | 0.9857 |
| standard-schema.ts | 5 | 2 | 0.6800 | 0.6000 | 5 | 2 | 0.6800 | 0.6000 |
| to-json-schema.ts | 35 | 1 | 1.0000 | 1.0000 | 27 | 1 | 1.0000 | 1.0000 |
| util.ts | 173 | 64 | 0.1231 | 0.1180 | 168 | 80 | 0.0499 | 0.0442 |
| versions.ts | 1 | 1 | 1.0000 | trivial | 1 | 1 | 1.0000 | trivial |
| visit.ts | 10 | 1 | 1.0000 | 1.0000 | 8 | 1 | 1.0000 | 1.0000 |
| zsf.ts | 19 | 1 | 1.0000 | 1.0000 | 19 | 1 | 1.0000 | 1.0000 |

- The merged file has as many nodes as the separate files without imports, so nothing was lost or duplicated.
- The two-edge cuts in the merged file come from `lab.PairSeams`, not from the CLI (see "How the CLI was run"). The single-edge cuts are from the CLI, and `lab.PairSeams` finds the same number.
- The per-file values above do not depend on `-max-cut`.

## Experiment D2: a program with one entry point as one file

Experiment D merges a library, whose exports are used from outside. This experiment merges a program that has a single entry point. The theorem predicts that all declarations reachable from the entry point lie in one island.

### Choice of program

| Candidate | Commit | Source files | Entry points | Library API |
|---|---|---|---|---|
| **t3-oss/create-t3-app** (`cli/`) | `4709861f7e67a15564c0460c13e7b4b6cfcae40d` (2025-12-13) | 36 | one `bin`, one function `main` | none: no `main`; `exports` names the same file as `bin`, which exports nothing |
| Nutlope/aicommits | `98e9c4e4ea025053d4ede2ed4ee08aed9b7e0419` (2026-10-27) | 43 | two `bin` names for one file, no main function | none |
| microsoft/inshellisense | `42b95084d364fe8bc0779ce175cd0a6b0e23a69f` (2026-12-21) | 51 | two `bin` names for one file, no main function | none |

create-t3-app was chosen before any candidate was measured. It is the only one with exactly one `bin` and one main function. It also needs no change to the code beyond the merge: the other two use anonymous default exports and dynamic `import()` between their own files, which would have to be rewritten by hand. Files: `cli/src/**/*.ts`; the project templates in `cli/template` are data, not part of the program. The code has no test files.

### Merge

`experiment-d2/merge.mjs` follows experiment D, with TypeScript 5.5.4.

1. The 36 files are concatenated in alphabetical order of their path. All 101 imports between them are dropped, and 163 references to another file's declaration become plain references.
2. Imports of npm packages and Node.js modules stay. The files contain 72 such statements. One module cannot import the same binding twice, so 56 repeated bindings are dropped, which leaves 18.
3. One name is renamed: `fs` means `fs` in some files and `fs-extra` in others, so the import from `fs-extra` becomes `fs$helpers_git`. No declaration of the program had to be renamed.

The npm packages are not installed, so errors about missing modules exist before and after the merge. The merge adds no unresolved name. It adds two "used before its declaration/assigned" errors for `DEFAULT_APP_NAME`, caused by the alphabetical order.

### Results

Parameters: `-max-cut 2 -min-cluster 3`, all from the CLI; `lab.PairSeams` finds the same number of cuts. The rows without imports leave out the import nodes, and their cuts come from `lab.PairSeams`.

| Version | Files | Non-trivial | Total n | Mean C | Mean normalizedCohesion | Files with one island |
|---|---|---|---|---|---|---|
| per file, with imports | 36 | 33 | 264 | 0.9688 | 0.9643 | 31 |
| per file, without imports | 36 | 17 | 76 | 0.9387 | 0.9235 | 15 |

| Version | n | Islands | C | normalizedCohesion | Largest island | Weak cuts, 1 edge | Weak cuts, 2 edges |
|---|---|---|---|---|---|---|---|
| merged, with imports | 94 | 1 | 1.0000 | 1.0000 | 94 | 1 | 4 |
| merged, without imports | 76 | 1 | 1.0000 | 1.0000 | 76 | 1 | 2 |

The five cuts with imports:

- 91/3: `const getNpmVersion` → `function checkForLatestVersion`
- 91/3: `const distPath` → `import path`, `const PKG_ROOT` → `const distPath`
- 91/3: `const runCli` → `const validateAppName`, `const parseNameAndPath` → `const removeTrailingSlash`
- 90/4: `const main` → `const getNpmVersion`, `const getNpmVersion` → `import execSync`
- 90/4: `const main` → `const renderTitle`, `const renderTitle` → `const getUserPkgManager`

### The prediction

**It holds.** The only statement that is not a declaration is `main().catch(…)` at the end of `index.ts`. Following calls, reads and type references from it, the TypeScript checker reaches all 94 top-level declarations: 76 of the program and 18 package imports. All 94 lie in one island.

- **Other islands:** none, with or without imports. The 76 declarations are connected through each other, not only through shared packages such as `path`.
- **Dead code:** none. The prediction that dead code may form other islands is therefore not tested by this program. The script does detect dead code: two unused declarations added to a copy of the source were reported as unreachable.
- **Reachable declarations outside the main island:** none. gohesion and the checker find the same 94 nodes and the same 250 undirected edges, so no frontend limitation affects this result.

This is one program of 36 files, so it illustrates the theorem and does not measure how common the result is.

## Experiment E: sheet for expert review

`expert-review.csv`: 268 components: 197 with C < 1 only, 50 with a weak cut only, 21 with both. Columns `rater1` and `rater2` (split / keep / unsure) and `notes` are empty. Several cuts in one component are separated by ` | `. The script refuses to overwrite a sheet that contains ratings.

Raters should know about error 1 above: in some rows C < 1 only because a script uses a store such as `$i18n`.
