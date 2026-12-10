package main

import (
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	tilePixels = 256
	tileCells  = 16
	cellPixels = tilePixels / tileCells
	worldSize  = 4096.0
	halfWorld  = worldSize / 2
	maxZoom    = 4
)

// Player is the public marker payload. Positions are interpolated client-side.
type Player struct {
	Name   string  `json:"name"`
	X      float64 `json:"x"`
	Z      float64 `json:"z"`
	World  string  `json:"world"`
	Health int     `json:"health"`
	Color  string  `json:"color"`
}

type playerSeed struct {
	Name   string
	CX     float64
	CZ     float64
	Radius float64
	Speed  float64
	Phase  float64
	Health int
	Color  string
}

var seeds = []playerSeed{
	{"EnderQueen", 220, -140, 380, 0.045, 0.2, 20, "#3ddc97"},
	{"RedstoneWizard", -540, 260, 300, 0.062, 1.4, 16, "#58a6ff"},
	{"PixelFarmer", 640, 520, 240, 0.038, 2.6, 20, "#f5b942"},
	{"NightshadePvP", -180, -620, 420, 0.071, 3.7, 9, "#ff5c6c"},
	{"CopperCraft", 860, -480, 200, 0.055, 4.4, 20, "#a78bfa"},
	{"AxolotlAndy", -820, -120, 260, 0.048, 5.1, 18, "#2dd4bf"},
	{"GlassCannon", 40, 780, 330, 0.066, 0.9, 12, "#fb7185"},
	{"TntTactician", -380, 860, 210, 0.042, 5.8, 20, "#facc15"},
}

func playersHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	now := time.Now()
	t := float64(now.UnixNano()) / 1e9

	players := make([]Player, 0, len(seeds))
	for _, seed := range seeds {
		angle := t*seed.Speed + seed.Phase
		x := seed.CX + seed.Radius*math.Cos(angle)
		z := seed.CZ + seed.Radius*math.Sin(angle*0.92)
		players = append(players, Player{
			Name:   seed.Name,
			X:      math.Round(x*10) / 10,
			Z:      math.Round(z*10) / 10,
			World:  "overworld",
			Health: seed.Health,
			Color:  seed.Color,
		})
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"online":    len(players),
		"world":     "overworld",
		"updatedAt": now.UTC().Format(time.RFC3339),
		"players":   players,
	})
}

// elevation is a cheap deterministic "terrain" field so adjacent tiles line up
// and the placeholder map looks like a world instead of random noise.
func elevation(x, y float64) float64 {
	return 0.55*math.Sin(x*0.013)*math.Cos(y*0.011) +
		0.30*math.Sin((x+y)*0.021) +
		0.15*math.Cos(x*0.041-y*0.037)
}

func clampByte(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

func terrainColor(h float64) (float64, float64, float64) {
	switch {
	case h < -0.34:
		return 42, 104, 158 // deep water
	case h < -0.24:
		return 58, 128, 184 // shallow water
	case h < -0.16:
		return 194, 178, 128 // sand
	case h < 0.16:
		return 74, 138, 66 // grass
	case h < 0.40:
		return 52, 104, 52 // forest
	case h < 0.58:
		return 112, 120, 132 // stone
	default:
		return 220, 228, 238 // snow
	}
}

func renderTile(z, x, y int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, tilePixels, tilePixels))

	// World blocks per cell at this zoom. Zoom 0 shows the whole 4096-block
	// world in one tile; each zoom level doubles the resolution.
	worldPerCell := worldSize / float64(uint(1)<<uint(z)) / float64(tileCells)

	for cy := 0; cy < tileCells; cy++ {
		for cx := 0; cx < tileCells; cx++ {
			wx := (float64(x*tileCells+cx)+0.5)*worldPerCell - halfWorld
			wy := (float64(y*tileCells+cy)+0.5)*worldPerCell - halfWorld

			h := elevation(wx, wy)
			r, g, b := terrainColor(h)

			// Fine texture so flat areas are not solid blocks of color.
			variation := 9 * math.Sin(wx*0.71+wy*1.27)
			c := color.RGBA{
				R: clampByte(r + variation),
				G: clampByte(g + variation*0.8),
				B: clampByte(b + variation*0.6),
				A: 255,
			}

			x0 := cx * cellPixels
			y0 := cy * cellPixels
			for py := y0; py < y0+cellPixels; py++ {
				for px := x0; px < x0+cellPixels; px++ {
					img.SetRGBA(px, py, c)
				}
			}
		}
	}

	// A faint tile border helps the canvas grid read as a map.
	border := color.RGBA{R: 8, G: 12, B: 18, A: 70}
	for i := 0; i < tilePixels; i++ {
		img.SetRGBA(i, 0, border)
		img.SetRGBA(0, i, border)
	}

	return img
}

func tileHandler(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/tiles/")
	path = strings.TrimSuffix(path, ".png")
	parts := strings.Split(path, "/")
	if len(parts) != 3 {
		http.NotFound(w, r)
		return
	}

	z, errZ := strconv.Atoi(parts[0])
	x, errX := strconv.Atoi(parts[1])
	y, errY := strconv.Atoi(parts[2])
	if errZ != nil || errX != nil || errY != nil || z < 0 || z > maxZoom {
		http.NotFound(w, r)
		return
	}

	n := 1 << z
	if x < 0 || y < 0 || x >= n || y >= n {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	if err := png.Encode(w, renderTile(z, x, y)); err != nil {
		log.Printf("encode tile %d/%d/%d: %v", z, x, y, err)
	}
}

func pageHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/favicon.ico" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(page))
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/", pageHandler)
	mux.HandleFunc("/api/players", playersHandler)
	mux.HandleFunc("/tiles/", tileHandler)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8090"
	}

	log.Printf("live player map listening on http://localhost:%s", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatal(err)
	}
}

// page is embedded so the binary is self-contained. No backticks appear inside
// this raw string, which keeps the Go source valid.
const page = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<title>AetherSMP - Live World Map</title>
<style>
  :root {
    --bg: #070b10;
    --panel: rgba(11, 17, 26, 0.86);
    --line: #1e2a3a;
    --text: #e6edf5;
    --muted: #8b9bb0;
    --green: #3ddc97;
    --blue: #58a6ff;
  }
  * { box-sizing: border-box; }
  html, body {
    margin: 0;
    padding: 0;
    height: 100%;
    overflow: hidden;
    background: var(--bg);
    color: var(--text);
    font-family: ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, sans-serif;
  }
  #map {
    position: fixed;
    inset: 0;
    width: 100%;
    height: 100%;
    cursor: grab;
    touch-action: none;
  }
  #map.grabbing { cursor: grabbing; }

  .hud, .zoom, .dimensions, .coords, .legend {
    position: fixed;
    z-index: 10;
    background: var(--panel);
    border: 1px solid var(--line);
    border-radius: 12px;
    backdrop-filter: blur(10px);
    box-shadow: 0 16px 40px rgba(0, 0, 0, 0.35);
  }

  .hud {
    top: 16px;
    left: 16px;
    right: 16px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    padding: 12px 16px;
    pointer-events: none;
  }
  .brand { display: flex; align-items: center; gap: 10px; font-weight: 700; font-size: 15px; }
  .brand-mark {
    width: 28px; height: 28px; border-radius: 8px; display: grid; place-items: center;
    background: linear-gradient(135deg, var(--green), #1f9d6b); color: #04140d;
    font-weight: 900; font-size: 14px;
  }
  .brand small { color: var(--muted); font-weight: 600; font-size: 12px; margin-left: 2px; }
  .hud-right { display: flex; align-items: center; gap: 8px; font-size: 12px; color: var(--muted); }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--green); animation: pulse 2s infinite; }
  @keyframes pulse {
    0% { box-shadow: 0 0 0 0 rgba(61,220,151,.45); }
    70% { box-shadow: 0 0 0 10px rgba(61,220,151,0); }
    100% { box-shadow: 0 0 0 0 rgba(61,220,151,0); }
  }
  .hud-right strong { color: var(--text); }

  .dimensions { top: 76px; left: 16px; display: flex; gap: 4px; padding: 4px; }
  .dimensions button {
    border: none; background: transparent; color: var(--muted);
    padding: 7px 12px; border-radius: 7px; font: inherit; font-size: 12px; font-weight: 600;
  }
  .dimensions button.active { background: rgba(61,220,151,.12); color: var(--green); }
  .dimensions button:disabled { opacity: .4; cursor: not-allowed; }

  .zoom { right: 16px; bottom: 16px; display: flex; align-items: center; gap: 4px; padding: 4px; }
  .zoom button {
    width: 34px; height: 34px; border: 1px solid transparent; border-radius: 8px;
    background: transparent; color: var(--text); font: inherit; font-size: 16px;
    font-weight: 700; cursor: pointer;
  }
  .zoom button:hover { background: rgba(255,255,255,.06); }
  .zoom #reset { width: auto; padding: 0 11px; font-size: 12px; color: var(--muted); }
  .zoom-label { font-size: 11px; color: var(--muted); padding: 0 8px; font-family: ui-monospace, Menlo, monospace; }

  .coords {
    left: 16px; bottom: 16px; padding: 9px 12px;
    font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
    font-size: 12px; color: var(--muted);
  }
  .coords b { color: var(--text); font-weight: 600; }

  .legend {
    left: 16px; bottom: 58px; padding: 9px 12px;
    font-size: 11px; color: var(--muted); display: flex; gap: 14px;
  }
  .legend span { display: inline-flex; align-items: center; gap: 5px; }
  .swatch { width: 9px; height: 9px; border-radius: 3px; display: inline-block; }

  .tooltip {
    position: fixed; z-index: 20; display: none; pointer-events: none;
    min-width: 168px; padding: 10px 12px;
    background: rgba(8, 12, 18, 0.95);
    border: 1px solid var(--line); border-radius: 10px;
    box-shadow: 0 12px 30px rgba(0,0,0,.45);
    font-size: 12px; line-height: 1.5;
  }
  .tooltip .name { font-size: 13px; font-weight: 700; margin-bottom: 2px; }
  .tooltip .meta { color: var(--muted); }
  .tooltip .health { color: var(--green); }

  @media (max-width: 620px) {
    .hud { left: 10px; right: 10px; top: 10px; padding: 10px 12px; }
    .brand small { display: none; }
    .dimensions { top: 66px; left: 10px; }
    .legend { display: none; }
    .coords { left: 10px; bottom: 10px; }
    .zoom { right: 10px; bottom: 10px; }
  }
  @media (prefers-reduced-motion: reduce) { .dot { animation: none; } }
</style>
</head>
<body>
<canvas id="map"></canvas>

<header class="hud">
  <div class="brand">
    <span class="brand-mark">A</span>
    AetherSMP <small>/ live map</small>
  </div>
  <div class="hud-right">
    <span class="dot"></span>
    <strong id="online">0</strong> online
    <span id="updated"></span>
  </div>
</header>

<div class="dimensions">
  <button class="active" type="button">Overworld</button>
  <button type="button" disabled title="Scaffold serves the overworld only">Nether</button>
  <button type="button" disabled title="Scaffold serves the overworld only">End</button>
</div>

<div class="legend">
  <span><i class="swatch" style="background:#4a8a42"></i> grass</span>
  <span><i class="swatch" style="background:#2a68a0"></i> water</span>
  <span><i class="swatch" style="background:#707884"></i> stone</span>
</div>

<div class="coords">x <b id="cx">0</b> &nbsp; z <b id="cz">0</b></div>

<div class="zoom">
  <button id="zin" type="button" aria-label="Zoom in">+</button>
  <button id="zout" type="button" aria-label="Zoom out">-</button>
  <button id="reset" type="button">Reset</button>
  <span class="zoom-label" id="zoomLabel">z2</span>
</div>

<div class="tooltip" id="tooltip"></div>

<script>
  var canvas = document.getElementById('map');
  var ctx = canvas.getContext('2d');
  var tooltip = document.getElementById('tooltip');

  var view = { w: window.innerWidth, h: window.innerHeight };
  var state = {
    zoom: 2,
    offsetX: 0,
    offsetY: 0,
    dragging: false,
    lastX: 0,
    lastY: 0,
    mouseX: 0,
    mouseY: 0,
    players: [],
    hover: null
  };

  var tileCache = {};

  function resize() {
    view.w = window.innerWidth;
    view.h = window.innerHeight;
    canvas.width = view.w;
    canvas.height = view.h;
  }
  window.addEventListener('resize', resize);
  resize();

  function mapSize() { return 256 * Math.pow(2, state.zoom); }

  function origin() {
    var size = mapSize();
    return {
      x: (view.w - size) / 2 + state.offsetX,
      y: (view.h - size) / 2 + state.offsetY
    };
  }

  function getTile(z, x, y) {
    var key = z + '/' + x + '/' + y;
    var entry = tileCache[key];
    if (!entry) {
      var img = new Image();
      entry = { img: img, ready: false };
      img.onload = function () { entry.ready = true; };
      img.src = '/tiles/' + z + '/' + x + '/' + y + '.png';
      tileCache[key] = entry;
    }
    return entry;
  }

  function updateZoomLabel() {
    document.getElementById('zoomLabel').textContent = 'z' + state.zoom;
  }

  function updateCoords(mx, my) {
    var o = origin();
    var size = mapSize();
    var wx = ((mx - o.x) / size) * 4096 - 2048;
    var wz = ((my - o.y) / size) * 4096 - 2048;
    document.getElementById('cx').textContent = Math.round(wx);
    document.getElementById('cz').textContent = Math.round(wz);
  }

  function draw() {
    var o = origin();
    var size = mapSize();

    var bg = ctx.createLinearGradient(0, 0, 0, view.h);
    bg.addColorStop(0, '#070b10');
    bg.addColorStop(1, '#0a1018');
    ctx.fillStyle = bg;
    ctx.fillRect(0, 0, view.w, view.h);

    ctx.fillStyle = '#05080c';
    ctx.fillRect(o.x - 7, o.y - 7, size + 14, size + 14);

    var n = 1 << state.zoom;
    var startX = Math.max(0, Math.floor((0 - o.x) / 256));
    var endX = Math.min(n - 1, Math.floor((view.w - o.x) / 256));
    var startY = Math.max(0, Math.floor((0 - o.y) / 256));
    var endY = Math.min(n - 1, Math.floor((view.h - o.y) / 256));

    for (var ty = startY; ty <= endY; ty++) {
      for (var tx = startX; tx <= endX; tx++) {
        var tile = getTile(state.zoom, tx, ty);
        var px = o.x + tx * 256;
        var py = o.y + ty * 256;
        if (tile.ready) {
          ctx.drawImage(tile.img, px, py, 256, 256);
        } else {
          ctx.fillStyle = '#0d1520';
          ctx.fillRect(px, py, 256, 256);
        }
      }
    }

    ctx.strokeStyle = 'rgba(61,220,151,.28)';
    ctx.lineWidth = 1;
    ctx.strokeRect(o.x, o.y, size, size);

    var hover = null;
    for (var i = 0; i < state.players.length; i++) {
      var p = state.players[i];

      // Smooth interpolation toward the last API position.
      p.cx += (p.tx - p.cx) * 0.08;
      p.cz += (p.tz - p.cz) * 0.08;

      var mx = o.x + ((p.cx + 2048) / 4096) * size;
      var my = o.y + ((p.cz + 2048) / 4096) * size;

      var dx = state.mouseX - mx;
      var dy = state.mouseY - my;
      if (dx * dx + dy * dy < 196) hover = { player: p, x: mx, y: my };

      ctx.beginPath();
      ctx.arc(mx, my, 7, 0, Math.PI * 2);
      ctx.fillStyle = p.color;
      ctx.fill();
      ctx.lineWidth = 2;
      ctx.strokeStyle = '#ffffff';
      ctx.stroke();

      ctx.font = '600 11px ui-sans-serif, system-ui, sans-serif';
      var label = p.name;
      var width = ctx.measureText(label).width;
      ctx.fillStyle = 'rgba(6,10,15,.82)';
      ctx.fillRect(mx - width / 2 - 5, my - 28, width + 10, 17);
      ctx.fillStyle = '#e6edf5';
      ctx.textAlign = 'center';
      ctx.fillText(label, mx, my - 16);
      ctx.textAlign = 'left';
    }

    state.hover = hover;
    if (hover) {
      tooltip.style.display = 'block';
      tooltip.style.left = Math.min(view.w - 200, state.mouseX + 16) + 'px';
      tooltip.style.top = Math.max(10, state.mouseY - 10) + 'px';
      tooltip.innerHTML =
        '<div class="name">' + hover.player.name + '</div>' +
        '<div class="meta">' + hover.player.world + ' &middot; ' +
        Math.round(hover.player.cx) + ', ' + Math.round(hover.player.cz) + '</div>' +
        '<div class="health">' + hover.player.health + '/20 health</div>';
    } else {
      tooltip.style.display = 'none';
    }

    requestAnimationFrame(draw);
  }

  function loadPlayers() {
    fetch('/api/players', { cache: 'no-store' })
      .then(function (res) { return res.json(); })
      .then(function (data) {
        var byName = {};
        state.players.forEach(function (p) { byName[p.name] = p; });

        state.players = data.players.map(function (p) {
          var old = byName[p.name];
          return {
            name: p.name,
            world: p.world,
            health: p.health,
            color: p.color,
            tx: p.x,
            tz: p.z,
            cx: old ? old.cx : p.x,
            cz: old ? old.cz : p.z
          };
        });

        document.getElementById('online').textContent = data.online;
        document.getElementById('updated').textContent =
          'updated ' + new Date(data.updatedAt).toLocaleTimeString();
      })
      .catch(function () {
        document.getElementById('updated').textContent = 'feed unavailable';
      });
  }

  function zoomAt(mx, my, delta) {
    var next = Math.max(0, Math.min(4, state.zoom + delta));
    if (next === state.zoom) return;

    var oldSize = mapSize();
    var o = origin();
    var fx = (mx - o.x) / oldSize;
    var fy = (my - o.y) / oldSize;

    state.zoom = next;
    var newSize = mapSize();
    state.offsetX = (mx - fx * newSize) - (view.w - newSize) / 2;
    state.offsetY = (my - fy * newSize) - (view.h - newSize) / 2;
    updateZoomLabel();
  }

  canvas.addEventListener('pointerdown', function (e) {
    state.dragging = true;
    state.lastX = e.clientX;
    state.lastY = e.clientY;
    canvas.classList.add('grabbing');
    canvas.setPointerCapture(e.pointerId);
  });

  window.addEventListener('pointermove', function (e) {
    state.mouseX = e.clientX;
    state.mouseY = e.clientY;
    if (state.dragging) {
      state.offsetX += e.clientX - state.lastX;
      state.offsetY += e.clientY - state.lastY;
      state.lastX = e.clientX;
      state.lastY = e.clientY;
    }
    updateCoords(e.clientX, e.clientY);
  });

  window.addEventListener('pointerup', function () {
    state.dragging = false;
    canvas.classList.remove('grabbing');
  });

  canvas.addEventListener('wheel', function (e) {
    e.preventDefault();
    zoomAt(e.clientX, e.clientY, e.deltaY < 0 ? 1 : -1);
  }, { passive: false });

  document.getElementById('zin').addEventListener('click', function () {
    zoomAt(view.w / 2, view.h / 2, 1);
  });
  document.getElementById('zout').addEventListener('click', function () {
    zoomAt(view.w / 2, view.h / 2, -1);
  });
  document.getElementById('reset').addEventListener('click', function () {
    state.zoom = 2;
    state.offsetX = 0;
    state.offsetY = 0;
    updateZoomLabel();
  });

  updateZoomLabel();
  loadPlayers();
  setInterval(loadPlayers, 2000);
  requestAnimationFrame(draw);
</script>
</body>
</html>
`
