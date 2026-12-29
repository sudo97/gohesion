# Measurements

| | |
|---|---|
| gohesion commit | `361618b8aff9f821963cbb5afe72efc610eeb460` (analysis code unchanged; this directory only adds scripts and results) |
| Go | go1.26.3 darwin/arm64 |
| GHC (experiment C) | 9.10.3 |
| Machine | Apple M4, 10 cores |

## Rerunning

From the repository root:

```sh
./paper/results/setup.sh                    # clones the projects at pinned commits, builds gohesion
go run ./paper/results/experiment-a         # about 25 minutes on 8 cores; -quick takes about 8
go run ./paper/results/experiment-b         # about 11 minutes
go run ./paper/results/experiment-c         # needs ghc
go run ./paper/results/experiment-d         # needs node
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

These come from gohesion's frontends as they are at this commit. They were not fixed, because the analysis code was not to be changed.

1. **Svelte `$:` statements are ignored.** `$: sum = a + b` creates neither a node nor an edge. The same component scores C = 0.5 when written with `$:` and C = 1 when written with `$derived`. 447 of the 965 Open WebUI components use `$:`; no Immich component does. The Open WebUI numbers over all components, and the totals, therefore understate cohesion and n. The subset table shows the components that are not affected. That subset also contains smaller components, so the difference between the two tables is not only the effect of `$:`.
2. **Some syntax is not parsed.** gohesion analyses a file even when its grammar fails on part of it, so declarations or edges can be missing. Affected: 49 Immich components (the `{@attach …}` tag in 12 of the 13 inspected), 3 Open WebUI components, 30 TypeORM files and 4 zod files. In TypeORM 28 of the 30 files parse without errors with the plain TypeScript grammar; gohesion uses the TSX grammar for `.ts` files, which rejects casts such as `<ColumnType>value`.
3. **Haskell and TypeScript scores are not comparable** with each other, because of the `external` nodes. The table with own declarations only shows how much of n is outside names.

## Experiment A: open-source Svelte

| Project | Commit | Files |
|---|---|---|
| immich-app/immich | `9fb8ce76f51f86d7d84e876dc7628e8fc3f00278` (2026-12-26) | `web/src/**/*.svelte` |
| open-webui/open-webui | `8f8ff29b4c6e869049ccc915b2d73ab5ff3f03d4` (2026-12-18) | `src/**/*.svelte` |

Excluded: `__test__`, `test`, `stories` and similar directories, `*.test.*`, `*.spec.*`, `*.stories.*`, `TestWrapper.svelte`, `node_modules`. In Immich this removes 3 files inside `web/src`. No file contains a generated-code marker. Parameters: `-max-cut 2 -min-cluster 3`. Open WebUI's count includes 215 icon components.

### All components

| Measure | immich | open-webui | total |
|---|---|---|---|
| components | 409 | 965 | 1374 |
| trivial, n = 0 | 23 | 63 | 86 |
| trivial, n = 1 | 26 | 31 | 57 |
| non-trivial | 360 | 871 | 1231 |
| non-trivial with one island | 289 of 360 (80.3%) | 548 of 871 (62.9%) | 837 of 1231 (68.0%) |
| mean C (non-trivial) | 0.9325 | 0.9108 | 0.9172 |
| mean normalizedCohesion (non-trivial) | 0.9139 | 0.8912 | 0.8979 |
| one island, 2–5 declarations | 121 of 140 (86.4%) | 299 of 344 (86.9%) | 420 of 484 (86.8%) |
| one island, ≥15 declarations | 44 of 64 (68.8%) | 112 of 296 (37.8%) | 156 of 360 (43.3%) |
| tail (C < 1) | 71 | 323 | 394 |
| tail: median normalizedCohesion | 0.6818 | 0.8012 | 0.7953 |
| tail: normalizedCohesion < 0.5 | 28 | 50 | 78 |
| tail: at least one isolated declaration | 65 | 311 | 376 |
| tail: no pair of declarations used together | 8 | 18 | 26 |
| ≥10 declarations | 115 | 415 | 530 |
| ≥10 declarations: C < 1 | 32 | 241 | 273 |
| ≥10 declarations: normalizedCohesion < 0.5 | 4 | 14 | 18 |
| with a weak cut | 31 | 50 | 81 |
| weak cut: of those, C = 1 | 19 | 22 | 41 |
| weak cut: only single-edge cuts | 9 | 17 | 26 |
| weak cut: at least one two-edge cut | 22 | 33 | 55 |
| median n, components with a cut | 12 | 28 | 17 |
| median n, C = 1 and no cut (non-trivial) | 6 | 3.5 | 5 |

### Only components without `$:` statements and without syntax errors

| Measure | immich | open-webui | total |
|---|---|---|---|
| components | 360 | 518 | 878 |
| trivial, n = 0 | 23 | 62 | 85 |
| trivial, n = 1 | 24 | 30 | 54 |
| non-trivial | 313 | 426 | 739 |
| non-trivial with one island | 259 of 313 (82.7%) | 373 of 426 (87.6%) | 632 of 739 (85.5%) |
| mean C (non-trivial) | 0.9357 | 0.9595 | 0.9494 |
| mean normalizedCohesion (non-trivial) | 0.9167 | 0.9399 | 0.9301 |
| one island, 2–5 declarations | 114 of 131 (87.0%) | 284 of 309 (91.9%) | 398 of 440 (90.5%) |
| one island, ≥15 declarations | 28 of 37 (75.7%) | 20 of 32 (62.5%) | 48 of 69 (69.6%) |
| tail (C < 1) | 54 | 53 | 107 |
| tail: median normalizedCohesion | 0.5679 | 0.6000 | 0.6000 |
| tail: normalizedCohesion < 0.5 | 24 | 17 | 41 |
| tail: at least one isolated declaration | 51 | 50 | 101 |
| tail: no pair of declarations used together | 7 | 12 | 19 |
| ≥10 declarations | 84 | 67 | 151 |
| ≥10 declarations: C < 1 | 19 | 19 | 38 |
| ≥10 declarations: normalizedCohesion < 0.5 | 3 | 2 | 5 |
| with a weak cut | 23 | 2 | 25 |
| weak cut: of those, C = 1 | 16 | 2 | 18 |
| weak cut: only single-edge cuts | 7 | 0 | 7 |
| weak cut: at least one two-edge cut | 16 | 2 | 18 |
| median n, components with a cut | 12 | 17 | 12 |
| median n, C = 1 and no cut (non-trivial) | 6 | 2 | 4 |

### 10 lowest normalizedCohesion (ties: more declarations first, then path)

| # | Component | n | Islands | C | normalizedCohesion |
|---|---|---|---|---|---|
| 1 | open-webui: `src/lib/components/chat/Messages/DiffBlock.svelte` | 6 | 6 | 0.1667 | 0.0000 |
| 2 | immich: `web/src/routes/(user)/workflows/[workflowId]/WorkflowStepDragImage.svelte` | 4 | 4 | 0.2500 | 0.0000 |
| 3 | immich: `web/src/lib/elements/Portal.svelte` | 3 | 3 | 0.3333 | 0.0000 |
| 4 | immich: `web/src/routes/(user)/places/PlacesControls.svelte` | 3 | 3 | 0.3333 | 0.0000 |
| 5 | immich: `web/src/routes/maintenance/RestoreFlowIntro.svelte` | 3 | 3 | 0.3333 | 0.0000 |
| 6 | immich: `web/src/routes/maintenance/RestoreFlowSelectBackup.svelte` | 3 | 3 | 0.3333 | 0.0000 |
| 7 | open-webui: `src/lib/components/chat/Messages/BackgroundWork.svelte` | 3 | 3 | 0.3333 | 0.0000 |
| 8 | immich: `web/src/routes/DownloadPanel.svelte` | 2 | 2 | 0.5000 | 0.0000 |
| 9 | immich: `web/src/routes/admin/users/[id]/FeatureSetting.svelte` | 2 | 2 | 0.5000 | 0.0000 |
| 10 | immich: `web/src/routes/auth/onboarding/OnboardingBackup.svelte` | 2 | 2 | 0.5000 | 0.0000 |

Number 1, `DiffBlock.svelte`, is an artefact of error 1: its four constants and two props are all used together in `$:` statements. Number 3, `Portal.svelte`, contains syntax that is not parsed (error 2).

### Illustrative cases

All four are from Immich (AGPL-3.0) and are affected by neither error 1 nor error 2. Paths are relative to `web/src/routes/(user)/`.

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

Every component was analysed with the gohesion CLI, except two: `chat/Chat.svelte` (6,208 edges in its largest island) and `chat/FileNav.svelte` (5,428). The CLI tries every pair of edges, which would take an estimated two to three hours for each of them. Their results come from `lab.PairSearch` (`lab/pairsearch.go`), which finds the same cuts with one linear bridge search per edge.

`lab.PairSearch` was checked against the CLI on all other components it supports: 408 in Immich and 961 in Open WebUI, 1,369 in total, with byte-identical JSON in every case. It does not support files that declare classes; those three components come from the CLI only.

The full run took 23 minutes on 8 parallel workers; the slowest component, `chat/MessageInput.svelte`, took all of them. `-quick` uses `lab.PairSearch` wherever it applies, takes about 8 minutes and writes identical files.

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

The listings in `experiment-c/listings/` were reconstructed from their descriptions, not copied from the article. Replace them with the article's text before citing these numbers.

listings: Invoice and InvoiceUtils compile with GHC 9.10.3.

typed: Invoice and InvoiceUtils compile with GHC 9.10.3.

| Listing | Nodes counted | n | Islands | C | normalizedCohesion | Weak cuts |
|---|---|---|---|---|---|---|
| listing1.ts | all (CLI) | 5 | 2 | 0.5200 | 0.4000 | none |
| listing2.ts | all (CLI) | 6 | 1 | 1.0000 | 1.0000 | 3/3 via function shippingCost -> function addTax |
| InvoiceUtils.hs | all (CLI) | 13 | 2 | 0.8580 | 0.8462 | 9/3 via function dueDate -> import Invoice; 8/4 via function invoiceTotal -> import Invoice |
| InvoiceUtils.hs | without imports and external names | 4 | 4 | 0.2500 | 0.0000 | – |
| typed/InvoiceUtils.hs | all (CLI) | 13 | 1 | 1.0000 | 1.0000 | 10/3 via function dueDate -> import Invoice; 8/5 via function invoiceTotal -> import Invoice |
| typed/InvoiceUtils.hs | without imports and external names | 4 | 4 | 0.2500 | 0.0000 | – |

- **Listing 1** and **listing 2** match the expectation.
- **Listing 3** matches without imports (4 islands, C = 0.25, normalizedCohesion = 0) but not with them: 2 islands instead of 1. The import `LineItem` is an island of its own, because gohesion does not know that the field `price` comes from `LineItem (..)`; it sees `price` as an external name. The variant in `listings/typed/`, whose code mentions the type `LineItem` in a local signature, has 1 island. Whether the article's listing gives 1 or 2 depends on whether it names `LineItem` outside the import.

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

## Experiment E: sheet for expert review

`expert-review.csv`: 435 components: 354 with C < 1 only, 41 with a weak cut only, 40 with both. Columns `rater1` and `rater2` (split / keep / unsure) and `notes` are empty. Several cuts in one component are separated by ` | `. The script refuses to overwrite a sheet that contains ratings.

Raters should know about error 1 above: many Open WebUI rows with C < 1 are there because `$:` statements are ignored.
