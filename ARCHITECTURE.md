# Architecture — Domain Model, Shape Generation, Symmetry and SWD

## Dependency boundaries

```text
 static/index.html + static/styles.css + static/code.js
                        │
                 localhost HTTP
                        │
                    API/
                        │
            InternalMapManipulation/
             ├─ shape operations
             ├─ map generation/symmetry
             └─ SWD serialization
                        │
                  DomainModel/
            (MapRequirements, MapData)
```

`DomainModel` does not depend on the HTTP API or binary SWD codec. Its `[y][x]` layers contain heights, logical textures, resource types and amounts, wildlife, start points and auxiliary information needed for fidelity. `TextureTriangles` preserves the two triangle texture layers in the native format; representing them as one tile enum alone would lose information. Raw headers/layers are retained when importing existing SWD files to support lossless details not represented in a logical enum. Creating a fresh `MapData` does **not** generate SWD bytes.

`main.go` embeds `static/` files with Go's `//go:embed` mechanism. When run without arguments, it binds `API/server.go` to an ephemeral loopback port (`127.0.0.1:0`) and opens the browser on Windows; when run with CLI flags, it delegates to `InternalMapManipulation.ExportFromCLI()`, which uses the same `Generate` pipeline.

For static browser hosting (e.g., GitHub Pages), `cmd/wasm/main.go` (`//go:build js && wasm`) compiles the same `InternalMapManipulation` engine to `static/settlers2.wasm` without `net/http` or OS dependencies, invoked via `static/wasm_worker.js`. `static/code.js` auto-detects whether `static/settlers2.wasm` is present and switches between loopback HTTP API calls (`Save and Run` enabled) and the local Web Worker (`Download SWD`).

## Generation pipeline

`UnifiedGenerate` runs a linear, domain-first pipeline and retries up to **36 attempts** with a deterministic seed-derived sequence (`rand.New(rand.NewSource(req.Seed))`) for crowded but feasible configurations. All attempts preserve the full requested capacities. Each attempt (`unifiedGenerateOnce`) executes:

1. **Decode and validate:** Convert the flat `LegacyMapRequest` JSON to `MapRequirements` (defaults: size `109` for 3/5/6p or `108` for 2/4p, `StartRadiusPercent: 55`, `MiningTerrainExpansion: 1`, `LandLevel: 1`). Validate player count (`2–6`), physical size (`64–140`), parity, resource counts (`0–1000` tiles, `0–40` clusters), lake settings (`0–10` lakes of `1–120` tiles), start radius (`10–90%`), forest fill (`0–85%`), height mode (`1`, `40`, `100`), mining terrain expansion (`0–8`), and variant arrays.
2. **Create the map:** Allocate `MapData` at the requested `MapSize × MapSize` via `NewMapData`, initialize land heights to `LandLevel`, and mark tiles outside the circular playable area (for 3/5/6 players) as `TextureMountain`. Square layouts use even dimensions (2/4 players); circular layouts use odd dimensions (3/5/6 players).
3. **Place HQs:** Choose a starting point for the source player via `chooseOrigin`. For circular maps, sample at the user-selected 10–90% radius with an angular offset within ±10% of the 360°/players sector; for square maps, sample uniformly within the source half/quarter with a 5-cell margin. Replicate to all player HQs via `RotatePointSized`, verifying playable land, 4-cell map-edge margins, and sector ownership, and reserve three hex steps of immediate HQ clearance (four hex steps for mines and surface stones).
4. **Generate masks:** `GenerateShape` / `GenerateShapeForPlayers` produces connected, odd-sided `[][]bool` footprints. Lake, mineral, empty-mountain, grouped-forest, surface-stone and wildlife placement share this shape-generation approach. Square layouts (2/4 players) use 4-direction connectivity so shapes stay connected after reflection.
5. **Validate and embed (source sector):** `ValidatePlacement` and the dedicated `Embed*` operations place masks onto the logical layers in order:
   - **Lakes:** Placed first with fish (strength 7) on every 4th cell; square modes keep a 1-cell land buffer along reflection seams and 8-neighbor lake separation so mirrored lakes cannot merge.
   - **Minerals and surface stones:** Mineral cluster cores remain reserved at full capacity separately from their terrain halo. `MineralTerrainMask` expands mountain texture by 0–8 full hex-neighbor rings (**default 1**) around the entire cluster capacity; active variants (`ConnectedPrefixForPlayers`) change ore type/count without altering terrain. Surface stones receive `TextureRocky` ground.
   - **Empty mountains:** Resource-free connected `TextureMountain` clusters.
   - **Grouped forests:** Connected tree clusters (`EmbedForest`).
6. **Fill vacant meadow:** Apply the `WoodsFillInRate` scatter pass on eligible unoccupied meadow cells in the source sector, recording scattered tree positions for replication.
7. **Place wildlife:** Embed wildlife clusters (`chooseAnimalPlacement` / `EmbedAnimals`) strictly inside already-placed contiguous grouped forest clusters and outside the 3-hex HQ clear zone.
8. **Replicate the source sector:** `ReplicateShapes` copies the source sector to all other players using literal matrix mirroring for 2/4 players and circular replication for 3/5/6 players (including scattered trees, with nearest-hex relocation on raster collision). Other sectors derive from the same source placements rather than independent randomization.
9. **Validate balance:** Before height/SWD passes, `collectDomainStats` and `validateParity` verify per-player equality across all resources, connected lake count/size/sector containment, fish-in-water, and unobstructed HQs; any violation fails the attempt.
10. **Preview-only path (`POST /api/map` / `GeneratePreview`):** Returns the preview JSON directly from the validated `MapData` (`makeDomainPreview`) without computing mountain heights or serializing SWD bytes.
11. **Height and SWD finalization (`POST /api/download`, `POST /api/save-and-run`, CLI / `Generate`):** Applies `RaiseMiningAreas` (inward BFS: 4-neighbor for 2/4p, 6-neighbor for 3/5/6p, reaching `landLevel + min(5, 2*(distance+1))`, i.e. height 6 for base land height 1), `RaiseOuterMountains` (3/5/6p outer ring ramp toward heights 12–20 with `smoothMountainNoise`), and `LimitNeighbourSlopes(m, 5)` (when `landLevel == 1`). Then `ToSWD` converts `MapData` via `ToLayers` (Gouraud shading on layer 12, area rebuild on layer 13 and header `0x5c–0x926`, HQ validation) and encodes `WORLD_V1.0` bytes via `encodeSWD`, followed by `validateSWDDimensions`, `MapDataFromSWD` round-trip balance parity verification, and starting-position validation.

## Replication modes

| Players | Active strategy | Constraints |
|---|---|---|
| 2 | Copy the right source half (`x >= n/2`) to the left half with both coordinate axes reflected (`(x, y) -> (n-1-x, n-1-y)`) | Literal matrix copying; square playable area |
| 4 | Reflect the bottom-right source quarter horizontally to the bottom-left, then reflect the bottom half vertically to the top half | Literal matrix copying; square playable area and horizontal/vertical sector boundaries |
| 3 | Rotate centers in raw X/Y, and rotate local source hex-cell offsets in 120° (2×60°) increments | Exact **local** hex transformation; not a globally exact X/Y rotation |
| 5 | Rotate placement centers by `n × 72°` in X/Y **and the entire mask by `n × 72°`**, then rasterize, repair and validate | Whole-mask rotation is mandatory; no old path or UI selector |
| 6 | Rotate centers in raw X/Y, and local hex offsets by multiples of 60° | Exact local hex transform combined with approximate global positioning |

The five-player method calls `RotateMask`, which preserves the source mask's number of active cells and repairs rasterization artifacts to maintain hex-connectedness. `resolveRotatedMask` additionally tests the resulting placement against the destination sector, neighboring objects and available space. For all circular layouts, position transforms take place around the actual center `(size-1)/2`. A perfect 72° automorphism of the regular hex lattice does not exist, so **resource parity and connectedness**, not exact cell-for-cell global rotation, are the acceptance conditions.

The legacy API field `rotateResourceMasks` is deliberately ignored, regardless of whether it is `true` or `false`. The removed `useOldCircularMethod` setting is also ignored. There is one active algorithm per player-count mode. These fields are omitted from newly saved UI projects but older JSON can still be loaded.

## Geometry, previews and terrain

- The circular playable region is a circle in **raw X/Y coordinates**. The optional `Hexagonal Projection` view (`q+r/2`, `r×sqrt(3)/2`, enabled only for circular 3/5/6-player modes) is visualization only and can make that circle look elliptical. Generated map geometry and SWD bytes remain unchanged.
- Rectangular source sampling for 2/4 players uses the available square map area, rather than constraining it to a circle. Lakes are kept separated across mirrored sector seams.
- Minerals cannot overlap, although resource-free outer mountain texture can overlap between nearby mining regions. New mining sites are sampled without the old preference to maximize overlap with existing mountain ground.
- The default land height is 1, water height is 0; levels 40 and 100 remain selectable for older maps. The height-100 setting is experimental.
- The preview canvas (720×720) offers Terrain, Terrain + Deposits and Deposits Only (defaulting to Terrain in `DEFAULT_SETTINGS`). Forest cells containing wildlife use a dark green preview color. The preview and comparison table are generated directly from the validated domain `MapData`, and the binary SWD is serialized only on export (`Download` or `Save and Run`).
- A generation error is displayed in a non-dismissible, high-contrast red `<div>` at the top-middle of the center preview panel (~10rem from its top) and clears on the next successful generation.

## SWD format and APIs

The codec writes a **2352-byte header**, followed by 14 blocks each containing a 16-byte descriptor and `width × height` payload bytes, and a final `0xff` end marker. Both the header (`0x1e`, `0x20`, `0x92c`, `0x92e`) and block descriptors encode the selected dimensions. Player HQ positions and relevant object markers are serialized together, and `rebuildAreasSized` rebuilds land/water area descriptors (up to 250 separate bodies) when terrain changes.

Relevant implementation files: `swd_codec.go`, `swd_codec_type.go`, `swd_validation.go`, `swd_areas.go`, `swd_compatibility.go`, `model_adapter.go`. Reference: https://settlers2.net/documentation/world-map-file-format-wldswd/ . External compatibility with The Settlers II: 10th Anniversary editor has not been verified in this environment.

`API/server.go` serves `GET /` and `GET /static/` alongside `POST /api/map`, `POST /api/download` and `POST /api/save-and-run` (with a 1 MiB request body limit, loopback-only `Host` enforcement, and same-origin `Origin` checks). `Save and Run` writes an atomic replacement under the host machine's Downloads directory, then attempts OS-associated opening of `.swd`; a launch failure is reported to the client. The browser cannot choose an arbitrary server filesystem path. `InternalMapManipulation/cli.go` provides an optional CLI exporter (`-out <file.swd>`) using the same `Generate` pipeline.

## Testing, reproducibility and non-goals

Tests in `tests/` exercise mask rotations, shape connectivity, request validation, resource equality for 2–6 players, dimensions, SWD parsing, variant invariants and HTTP behavior. The Go commands are `go test ./...` and `go vet ./...`; the browser script can be syntax-checked with `node --check static/code.js`.

A fixed seed is expected to produce repeatable output **within this version** for identical settings. It is not intended to be byte-identical to archived algorithms. Infeasible placement produces HTTP 422 and a visible UI error rather than a truncated or partially exported map. Native S2M export and a verified in-game integration test are outside the currently demonstrated implementation.
