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
2. **Create the map:** Compute SWD dimensions via `MapDimensions(PlayableDiameter, MapSymmetry)` (`(D+8) × (D+8)` square for 3/5/6p to include `CircularOuterMarginRows = 4` outer-border rows on top and bottom, `D × D` for 2p, and `D × (D-1)` for 4p so `W ≥ H` and no unused right-hand strip appears in square-canvas editors). Allocate `MapData` via `NewMapData(W, H, players)`, initialize land heights to `LandLevel`, and for circular layouts (3/5/6p) mark tiles outside the inscribed integer physical hex disk `dq² + dq·dr + dr² ≤ R²` (where `R = CircularRadius(W, H)`) as a 2-hex `TextureMountain` ring (`R < d ≤ R+2`) surrounded by `TextureSnow` (`d > R+2`, raw SWD `SWDTextureSnow = 0x02`).
3. **Place HQs:** Choose a starting hex for the source player via `chooseOriginHex` (at the user-selected 10–90% physical hex radius with ±10% angular spread for circular maps, or uniformly inside the source half/quadrant for 2/4p). Replicate to all player HQs via `TransformHex`, verifying playable land, 4-cell map-edge margins, 3-hex clear zone containment, and sector ownership.
4. **Generate hex masks:** `GenerateHexMask` produces compact, 6-neighbour-connected `HexMask` footprints stored as ordered relative axial `Hex` offsets from `(0, 0)`. Lake, mineral, empty-mountain, grouped-forest, surface-stone and wildlife placement share this generator.
5. **Validate and embed (source sector):** `ValidateHexPlacement` and `Embed*Hex` place masks onto the logical layers in order:
   - **Lakes:** Placed first with fish (strength 7) on every 4th cell; every lake cell and all 6 of its odd-r hex neighbours remain strictly inside sector 0 so replicated lakes can never touch or merge across sector boundaries.
   - **Minerals and surface stones:** Mineral cluster cores remain reserved at full capacity separately from their terrain halo. `MineralTerrainHexMask` expands mountain texture by 0–8 full hex-neighbour rings (**default 1**) around the entire cluster capacity; active variants (`HexMask.Prefix`) change ore type/count without altering terrain. Surface stones receive `TextureRocky` ground.
   - **Empty mountains:** Resource-free connected `TextureMountain` clusters.
   - **Grouped forests:** Connected tree clusters (`EmbedForestHex`).
6. **Fill vacant meadow:** Apply the `WoodsFillInRate` scatter pass on eligible unoccupied meadow hexes in sector 0.
7. **Place wildlife:** Embed wildlife clusters (`chooseAnimalPlacementHex` / `EmbedAnimalsHex`) strictly inside already-placed contiguous grouped forest clusters and outside the 3-hex HQ clear zone.
8. **Replicate the source sector:** `ReplicateShapes` copies sector 0 to all other players using **exact cell-by-cell hex-lattice automorphisms** for 2, 3, 4 and 6 players (zero rounding, zero holes, zero repair), and physical hex rotation (`RotateHexMask` + `CubeRound`) with halo re-expansion from each resolved rotated core for 5 players.
9. **Validate balance:** Before height/SWD passes, `collectDomainStats` and `validateParity` verify per-player equality across all resources, connected odd-r lake count/size/sector containment, fish-in-water, and unobstructed HQs; any violation fails the attempt.
10. **Preview-only path (`POST /api/map` / `GeneratePreview`):** Returns the preview JSON directly from the validated `MapData` (`makeDomainPreview`) without computing mountain heights or serializing SWD bytes.
11. **Height and SWD finalization (`POST /api/download`, `POST /api/save-and-run`, CLI / `Generate`):** Applies `RaiseMiningAreas` (inward BFS over true Settlers II odd-r 6-neighbours), `RaiseOuterMountains` (3/5/6p outer ring ramp using physical hex radius toward heights 12–20 with `smoothMountainNoise`), and `LimitNeighbourSlopes(m, 5)` over odd-r neighbours (when `landLevel == 1`). Then `ToSWD` converts `MapData` via `ToLayers` (Gouraud shading on layer 12, odd-r area rebuild on layer 13 and header `0x5c–0x926`, HQ validation) and encodes `WORLD_V1.0` bytes via `encodeSWD`, followed by `validateSWDDimensions(W, H)`, `MapDataFromSWD` round-trip balance parity verification, and starting-position validation.

## Replication modes

| Players | Active strategy | SWD dimensions (`W × H`) | Constraints |
|---|---|---|---|
| 2 | Exact 180° odd-r hex point reflection `(x, y) -> (W-1-x, H-1-y)` | Even `W = D`, even `H = D` | Exact hex-lattice bijection; square SWD |
| 4 | Exact odd-r horizontal and vertical hex reflections preserving row parity | Even `W = D`, odd `H = D - 1` | Exact 6-neighbour hex bijection; 1-tile neutral meadow seam along axes |
| 3 | Exact global 120° cube rotation `Rotate60(center, 2*k)` over 3 exact cube triants | Odd `W = H = D + 8` | Exact cell-for-cell bijection; zero rounding or holes; centered circular hex disk with ≥4-row mountain margin on all sides |
| 5 | Rotate centres and full `HexMask`s by `k × 72°` in physical hex space (`CubeRound`), repair frontier, expand mine halos from resolved cores | Odd `W = H = D + 8` | No 5-fold hex automorphism exists; preserves counts, connectivity and variant terrain invariance |
| 6 | Exact global 60° cube rotation `Rotate60(center, k)` over 6 exact cube sextants | Odd `W = H = D + 8` | Exact cell-for-cell bijection; zero rounding or holes; centered circular hex disk with ≥4-row mountain margin on all sides |

All internal geometry operates in axial/cube `Hex{Q, R}` coordinates (`DomainModel/hex.go`) and converts via bitwise `odd-r` transforms (`q = x - (y - (y&1))>>1`, `r = y`) at the SWD storage boundary. The integer squared physical radius `dq² + dq·dr + dr²` is strictly invariant under all 60°/120°/180° rotations and reflections, giving exact per-player playable hex counts for 2, 3, 4 and 6 players.

The legacy API field `rotateResourceMasks` is deliberately ignored, regardless of whether it is `true` or `false`. The removed `useOldCircularMethod` setting is also ignored. There is one active algorithm per player-count mode. These fields are omitted from newly saved UI projects but older JSON can still be loaded.

## Geometry, previews and terrain

- Maps use true **Settlers II `odd-r` hexagonal geometry** (`px = x + 0.5*(y&1)`, `py = y*√3/2`). The preview canvas (720×720) defaults to `Hexagonal Grid (Settlers II)` showing true 1:1 circles and rotated hex shapes; `Raw SWD Array` remains available as an inspection view of stored `[y][x]` indices.
- Rectangular source sampling for 2/4 players uses the available square map area, rather than constraining it to a circle. Lakes are kept separated across mirrored sector seams.
- Minerals cannot overlap, although resource-free outer mountain texture can overlap between nearby mining regions. New mining sites are sampled without the old preference to maximize overlap with existing mountain ground.
- The default land height is 1, water height is 0; levels 40 and 100 remain selectable for older maps. The height-100 setting is experimental.
- The preview canvas (720×720) offers Terrain, Terrain + Deposits and Deposits Only (defaulting to Terrain in `DEFAULT_SETTINGS`). Forest cells containing wildlife use a dark green preview color. The preview and comparison table are generated directly from the validated domain `MapData`, and the binary SWD is serialized only on export (`Download` or `Save and Run`).
- A generation error is displayed in a non-dismissible, high-contrast red `<div>` at the top-middle of the center preview panel (~10rem from its top) and clears on the next successful generation.

## SWD format and APIs

The codec writes a **2352-byte header**, followed by 14 blocks each containing a 16-byte descriptor and `width × height` payload bytes, and a final `0xff` end marker. Both the header (`0x1e`, `0x20`, `0x92c`, `0x92e`) and block descriptors encode the selected dimensions. Player HQ positions and relevant object markers are serialized together, and `rebuildAreasSized` rebuilds land/water area descriptors (up to 250 separate bodies) when terrain changes.

Relevant implementation files: `swd_codec.go`, `model_adapter.go`. Reference: https://settlers2.net/documentation/world-map-file-format-wldswd/ . External compatibility with The Settlers II: 10th Anniversary editor has not been verified in this environment.

`API/server.go` serves `GET /` and `GET /static/` alongside `POST /api/map`, `POST /api/download` and `POST /api/save-and-run` (with a 1 MiB request body limit, loopback-only `Host` enforcement, and same-origin `Origin` checks). `Save and Run` writes an atomic replacement under the host machine's Downloads directory, then attempts OS-associated opening of `.swd`; a launch failure is reported to the client. The browser cannot choose an arbitrary server filesystem path. `InternalMapManipulation/cli.go` provides an optional CLI exporter (`-out <file.swd>`) using the same `Generate` pipeline.

## Testing, reproducibility and non-goals

Tests in `tests/` exercise mask rotations, shape connectivity, request validation, resource equality for 2–6 players, dimensions, SWD parsing, variant invariants and HTTP behavior. The Go commands are `go test ./...` and `go vet ./...`; the browser script can be syntax-checked with `node --check static/code.js`.

A fixed seed is expected to produce repeatable output **within this version** for identical settings. It is not intended to be byte-identical to archived algorithms. Infeasible placement produces HTTP 422 and a visible UI error rather than a truncated or partially exported map. Native S2M export and a verified in-game integration test are outside the currently demonstrated implementation.
