# Implementation

Scaffold for **Live Player World Map** (project 25).

## What works now

- Go 1.22 `net/http` server, standard library only, single embedded HTML page.
- `GET /tiles/{z}/{x}/{y}.png` generates a real 256x256 PNG tile on demand using a deterministic elevation field and a terrain palette (water / sand / grass / forest / stone / snow). Adjacent tiles line up; zoom levels 0-4 are supported.
- Tiles are cached by the browser (`Cache-Control: public, max-age=3600`) and by the client in memory.
- `GET /api/players` returns 8 mock players with `name`, `x`, `z`, `world`, `health`, and a marker color. Positions move on a slow orbit so the map is visibly live.
- Canvas map with drag-to-pan, wheel zoom, +/- and reset controls, coordinate readout, and a player tooltip on hover.
- Player markers interpolate toward each new API position, so they glide instead of teleporting. The roster refreshes every 2 seconds.
- Dark HUD, dimension tabs (overworld active; nether/end marked as scaffold-only), and a terrain legend.
- No `.mca` parsing, WebSocket, Redis, or real game server - tiles and positions are generated.

## Next 5 steps (from the README)

1. Implement the `.mca` region parser (sector table -> zlib NBT -> block palette) against real region fixtures and replace the synthetic terrain generator.
2. Add a tile render worker and a Redis + disk tile cache keyed by region mtime, with `ETag`/`immutable` headers.
3. Add the WebSocket position feed (plugin -> Redis pub/sub -> gateway) with reconnect/backpressure instead of 2s polling.
4. Add the nether/end layers, heatmap toggle, and search/jump to player or coordinates.
5. Add per-IP tile rate limiting, stale-tile fallback when the backend is offline, and the staff/vanished-player RBAC gate.

## Run

```bash
go run .
# or: go build -o live-player-world-map . && ./live-player-world-map
```

Open http://localhost:8090 (override with `PORT=9000 go run .`). Drag to pan, scroll to zoom, hover a marker for details.
