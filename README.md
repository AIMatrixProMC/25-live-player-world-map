# Live Player World Map

> **Status:** working implementation with tests where applicable. Notes: [IMPLEMENTATION.md](IMPLEMENTATION.md).

> **One-liner:** Your own Dynmap/BlueMap-style web map — world chunks rendered in the browser with player markers moving live over them.
> **Tier:** Websites
> **Difficulty:** ★★★★☆ (4/5 — binary `.mca` parsing, tile pyramids, and WebGL rendering are real systems work)
> **Est. time:** 5 weeks part-time
> **Stack:** Next.js + MapLibre GL JS (or PixiJS canvas tile renderer) + Node `.mca` chunk parser worker + Redis pub/sub + WebSocket player positions.

## Why this project
Big servers run on massive worlds — thousands of players building, raiding, and PvP-ing across millions of chunks — and the map is one of the most-used community features on any serious SMP. Players use it to scout builds, find bases on no-rules servers, coordinate events, and stream their world for content. Server owners care because a live map is retention: it gives players a reason to open your site even when they can't log in, and it's the kind of visible, "wow" feature that gets shared. Existing options (Dynmap, BlueMap) are heavy Java plugins that render the whole world to disk; building your own proves you can do it leaner and with a modern frontend.

The engineering depth here is the fun part. Minecraft stores chunks in region files (`.mca`) — a binary format with a 8 KiB sector table, zlib-compressed NBT payloads, and block data packed per-palette. You need a worker that reads only the chunks in view, decodes block palettes into pixels, and renders tiles at zoom levels from world coordinates (a tile pyramid: zoom 0 = whole world, zoom N = one chunk per tile). On top of that sits live state: player positions streamed from the game backend over a WebSocket, interpolated smoothly so markers glide instead of teleporting, with Redis pub/sub so every browser sees the same positions without hammering the game server. Rendering a 512×512 chunk area at 60fps in the browser means WebGL (MapLibre or a PixiJS tile layer), not DOM elements.

It also proves cross-stack fluency in a way that reads immediately to a server owner: binary format parsing (the same class of work as reading `.mca` for world backups), a tile server with sensible caching (`ETag`, `Cache-Control`, gzip), a WebSocket layer with backpressure, and a WebGL frontend — all in one project you can link to. It's the most visually impressive thing on this list: a DM with a link shows your map of a real world with players crawling across it in seconds.

## Features
- [ ] World map view with zoom/pan (MapLibre GL or PixiJS tile layer), covering overworld, nether, and end as separate layers
- [ ] `.mca` region-file parser: sector table → zlib NBT → block palette → per-block color lookup, run in a worker thread off the request path
- [ ] Tile pyramid server: `/tiles/{world}/{z}/{x}/{y}.png` with `ETag` + `Cache-Control: immutable` for rendered tiles
- [ ] On-demand rendering with tile caching — only the chunks in view are decoded, never the whole world
- [ ] Live player markers: WebSocket stream of `{uuid, x, z, world, name}`, client-side interpolation (lerp) so markers glide at 60fps
- [ ] Player click → tooltip with name, health, dimension, last-seen; optional "spectate" jump-to marker
- [ ] Search box: jump to player, coordinates, or a saved landmark (spawn, nether hub, economy market)
- [ ] Coordinate readout + copy-coordinates button on hover (players share coords constantly)
- [ ] Heatmap toggle: player density over the last 24h, computed from position samples in Redis
- [ ] Staff-only mode: show vanished players / teleport-click when the viewer has a staff role (RBAC on the WS channel)
- [ ] Chunk version invalidation: when a region file changes on disk, its cached tiles are evicted (mtime-based ETag)
- [ ] Fallback: if the game backend is offline, the map serves last-known tiles with a stale banner instead of blanking
- [ ] Dimension-aware markers: nether/end players render on the correct layer with a dimension badge in the tooltip
- [ ] Anti-abuse: rate-limit tile requests per IP, and never expose ungenerated chunks or player positions to unauthorized viewers

## Architecture
```mermaid
flowchart TD
    A[Player browser - MapLibre GL / PixiJS] -->|WSS player positions| B[Next.js API + WebSocket gateway]
    A -->|GET /tiles x y z| C[Tile server route]
    C --> D[Tile cache - Redis + disk, ETag immutable]
    D -->|miss| E[Render worker - chunk → pixel tile]
    E --> F[".mca parser - region sectors + zlib NBT + palettes"]
    F --> G[(Region files on disk / S3)]
    H[Game server plugin - position broadcast] -->|publish| I[Redis pub/sub - player channel]
    I --> B
    B --> J[RBAC - staff see vanished players]
```

## Tech stack
| Layer | Choice | Why this one |
|---|---|---|
| Frontend map | MapLibre GL JS | WebGL vector/raster tile rendering, smooth zoom/pan, and a custom raster source fits the tile-pyramid model perfectly |
| Alt renderer | PixiJS | If a fully custom canvas tile layer is preferred; batched sprite rendering for chunk tiles |
| Chunk parsing | Worker threads + `zlib` + `nbt` parser (custom or `prismarine-nbt`) | Keeps heavy binary decode off the main thread and off the HTTP event loop |
| Tile format | PNG tiles at 256×256, 4×4 chunks per tile at max zoom | Standard tile pyramid → trivially cacheable, works with any map lib |
| Live positions | Socket.IO over WSS + Redis pub/sub | Fan-out to every viewer with one publish from the game plugin |
| Position source | Small game plugin sending `playermove` events, or RCON/`/data` polling fallback | A plugin push is cheaper and smoother than polling the server |
| Cache | Redis + local disk for tile PNGs, `ETag`/`immutable` headers | Tiles are immutable per chunk version → aggressive caching is safe |
| Deploy | Vercel (web) + Fly.io/Railway (tile worker) + Upstash (Redis) | Static web tier; the parser worker needs a persistent disk for region files |

## Repository structure
```text
live-world-map/
├── app/
│   ├── layout.tsx
│   ├── page.tsx                        # map shell + controls
│   ├── api/
│   │   ├── tiles/[world]/[z]/[x]/[y]/route.ts   # PNG tile, ETag + cache
│   │   ├── players/route.ts            # snapshot of positions (REST fallback)
│   │   └── search/route.ts             # player / coords / landmark lookup
│   └── map/[world]/page.tsx            # per-dimension route
├── components/
│   ├── MapView.tsx                     # MapLibre init, raster source, controls
│   ├── PlayerMarkers.tsx               # lerp interpolation + clustering
│   ├── PlayerTooltip.tsx
│   ├── CoordReadout.tsx                # hover coords + copy button
│   ├── LayerToggle.tsx                 # overworld/nether/end + heatmap
│   └── StaleBanner.tsx
├── lib/
│   ├── socket.ts                       # client socket + reconnect
│   ├── interpolate.ts                  # marker lerp at 60fps
│   ├── tiles.ts                        # tile math: world↔z/x/y, chunk ranges
│   └── rbac.ts                         # staff visibility of vanished players
├── workers/
│   ├── tile-render.ts                  # chunk palette → PNG tile
│   └── mca-parser.ts                   # region sector table + zlib NBT decode
├── plugin/
│   └── PositionBroadcastPlugin.java    # publishes playermove → Redis
├── config/colors.json                  # block-id → color palette
├── tests/mca-parser.test.ts            # fixtures from real .mca regions
├── tests/tile-math.test.ts             # world↔tile coordinate round-trips
├── tests/interpolate.test.ts           # marker lerp correctness + jitter
├── fixtures/regions/                   # small checked-in .mca test regions
└── README.md
```

## Milestones
- [ ] Week 1: Tile-math library (world coords ↔ z/x/y ↔ chunk ranges) with round-trip tests; MapLibre shell rendering static placeholder tiles; coordinate readout + copy button.
- [ ] Week 2: `.mca` parser (sector table, zlib NBT, block palettes) against real region fixtures; block-color palette; worker thread decodes chunks into a PNG tile on request.
- [ ] Week 3: Tile server route with Redis + disk cache and `ETag`/`immutable` headers; zoom-level pyramid; nether/end layer toggle; stale-banner fallback when regions are missing.
- [ ] Week 4: Position broadcast plugin → Redis pub/sub → Socket.IO gateway → interpolated player markers; player tooltip + search/jump; rate limiting on tile requests.
- [ ] Week 5: Heatmap toggle, staff/vanished-player RBAC on the WS channel, performance pass (tile render p95, 60fps marker load test), deploy, demo video, case study.

## Benchmarks & metrics
| Metric | Target | How to measure |
|---|---|---|
| Tile serve latency (cache hit) | < 60 ms p95 | Timing middleware on `/api/tiles`, 7-day p95 |
| Tile render (cache miss, cold chunk) | < 500 ms p95 | Worker timing logged per render, p95 over 1k tiles |
| Player marker update → visible | < 500 ms p95 | Timestamp in WS payload vs. client `requestAnimationFrame` render |
| Map interaction frame rate | ≥ 55 fps during pan/zoom | Chrome Performance recording + `FPSMeter` during scripted pan |
| Map page Lighthouse (initial load) | ≥ 85 | Lighthouse CI on PR |
| Tile cache hit rate | ≥ 90% after warm-up | Redis hit/miss counters over a 24h seeded session |

## Demo & write-up plan
- Demo video (2 min): open the map → pan across a real world → zoom into a base → player markers glide in live → click a player for the tooltip → copy coordinates → toggle the nether layer → flip the heatmap.
- Live demo URL: deploy to `map.<yourdomain>.dev` with a seeded world (a few `.mca` regions checked in or pulled from CI fixtures) and a simulated position feed so the markers move without your game server running.
- Systems beat: split-screen showing the tile request waterfall (cache hits + one cold render) and the WS payload arriving from the plugin.
- Parser beat: 20 seconds decoding a real `.mca` region in a test and printing block-palette stats — proves the binary format work, not just the pretty map.

**Blog post title:** *"Building a Dynmap you actually control: parsing .mca regions and rendering live tiles in the browser"*

## Hiring pitch
> Players love a live map, and Dynmap-style plugins cost you disk and RAM at scale — I build custom world maps with a lean `.mca` tile pipeline and player markers that move in real time. It's the feature that makes your server's site worth opening every day.
