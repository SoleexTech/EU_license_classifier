#!/usr/bin/env python3
# Copyright 2026 Soleex BV
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

"""The README's 3D pictures, path traced in Blender: the scenes of scene3d.py, meshed and rendered with Cycles.

scene3d.py ray-marches the Soleex 3D kit's signed distance fields (SDFs) straight to pixels. This script
turns the same SDFs into meshes and renders them with Blender's Cycles at 4K, so the light is path traced:
soft shadows, light bouncing between the white parts, the lit lines lighting what stands near them. The
scenes, the camera, the crop and the anchors all come from scene3d.py, so the pictures line up with its own
and its compose step takes them unchanged.

For each scene:
  mesh    The scene's own GLSL map() is sampled in headless Chromium (WebGL2) on a grid of 64^3 bricks: coarse
          where only the platform is, fine (GRID) around everything else. Marching cubes makes the triangles;
          the normals and the materials come from the SDF itself, at every vertex and every face. Where painted
          details meet (eyes, icons, text lines), the faces are split further, so that their edges are clean.
  LEDs    The platform's lit lines are the scene's ledFloor() and ledEdge(), which the kit draws in its shader
          rather than models: they are baked into an emission texture on the GPU, from the same GLSL.
  render  Blender builds the kit's palette, its key, fill and rim lights and its sky, and Cycles renders the
          light on every part and, apart, the parts' own glow (the kit's emission pass).
  look    As the kit's shader does, its tone curve goes over the light and the glow is added on top; then the
          kit's bloom (hitl3d.post), and the crop and anchors of scene3d.py.

Install (Python 3.13; bpy is Blender 5.3 as a Python module):

    python3.13 -m venv .venv-blender
    .venv-blender/bin/pip install -r scripts/brand/requirements-blender.txt

Like scene3d.py it drives Chromium through Playwright: set CHROME_PATH to a Chromium binary where Playwright
has no browser of its own. The kit is not part of this repository; give its tools folder with --kit (or
SOLEEX_3D_KIT).

    .venv-blender/bin/python scripts/brand/blender3d.py render --kit PATH [overview] [footer] [--quick]

It writes renders/<name>.webp and <name>.json, as scene3d.py does, and <name>.png (lossless, not committed).
"""

import argparse
import asyncio
import http.server
import importlib
import json
import math
import os
import pathlib
import subprocess
import sys
import tempfile
import threading
import time

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import scene3d  # noqa: E402  the scenes, the camera and the anchors

# Grid steps in world units, around the objects; COARSE_K times coarser on the bare platform. At 4K one pixel
# of the overview is 0.0022 units and one of the footer 0.0044, so the fine grid is under a pixel in both; the
# footer's is coarser so that its nine robots fit in memory (about 12 GB at the peak for either scene).
GRID = {"overview": 0.002, "footer": 0.003}
COARSE_K = 4
REFINE = 2                   # times the faces along painted edges are halved: 0.5 mm there
SAMPLES = 128
# Light levels, matched to the kit's shading: a sun of strength S lights a white face as the kit's light of
# S / pi does. bounce: the share of the glowing parts' light that falls on what is near them (the kit adds only a
# faint green bounce from the floor). exposure scales the light before the kit's tone curve.
LIGHT = dict(key=3.0, fill=0.55, rim=0.6, world=0.6, bounce=0.4, exposure=1.0)
KEY_COLOUR = (1.0, 0.97, 0.935)        # the kit's (1.0, 0.965, 0.91), a little cooler: light bouncing between the
                                       # white parts warms them, which the kit's shading does not do
COAT = dict(roughness=0.07, ior=1.8)   # the platform top's clear coat: about the kit's faint, sharp mirror
RAISED_GLOW = 0.45           # the raised green's own light, where the kit's lit green has 1.0

N = 64                       # samples on a brick's side; a brick has N-1 cells
TW, TH = 512, 256            # a brick's tile in the grid pass: two voxels per pixel
CAN = 4096                   # grid pass canvas: 128 bricks per draw
PER = (CAN // TW) * (CAN // TH)
CHUNK = 1_500_000            # points per request: the browser reports every request body to Playwright


def log(*a):
    print(time.strftime("%H:%M:%S"), *a, flush=True)


# --- the GPU side: sampling the scene's GLSL in Chromium -----------------------------------------------------

MAIN = r'''
uniform vec3 uBase[PER]; uniform float uH; uniform float uE; uniform highp sampler2D uPts; uniform int uNPts;
uniform vec2 uLo; uniform float uTexel; uniform int uRow0;
void main(){
  ivec2 f=ivec2(gl_FragCoord.xy);
  if(uMode==0){                                   // distances on a brick's grid, 16 bits each, two per pixel
    int bi=(f.y/TH)*(CAN/TW) + f.x/TW; int lx=f.x%TW, ly=f.y%TH;
    vec4 o=vec4(0.0);
    for(int k=0;k<2;k++){
      int v=(ly*TW+lx)*2+k;
      vec3 p=uBase[bi]+vec3(float(v%N), float((v/N)%N), float(v/(N*N)))*uH;
      float d=clamp(map(p).x/(8.0*uH),-1.0,1.0);
      float u=floor((d*0.5+0.5)*65535.0+0.5); float hi=floor(u/256.0); float lo=u-hi*256.0;
      if(k==0){ o.x=hi; o.y=lo; } else { o.z=hi; o.w=lo; }
    }
    outColor=o/255.0; return;
  }
  if(uMode==3){                                   // the platform's lit lines, as the kit's matl() draws them
    vec2 q=uLo+(vec2(f.x, f.y+uRow0)+0.5)*uTexel;
    float dl=min(ledFloor(q), ledEdge(q));
    float line=clamp((0.013-dl)/uTexel+0.5, 0.0, 1.0);
    float halo=0.12*exp(-dl*9.0)+0.014*exp(-dl*2.4);
    outColor=vec4(line+(1.0-line)*halo, line, 0.0, 1.0); return;
  }
  int i=f.y*CAN+f.x;                              // a list of points: the distance and material, or the normal
  if(i>=uNPts){ outColor=vec4(0.0); return; }
  vec3 p=texelFetch(uPts, ivec2(i%CAN, i/CAN), 0).xyz;
  vec2 h=map(p);
  if(uMode==1){ outColor=vec4(h.x, h.y, 0.0, 1.0); return; }
  const vec2 k=vec2(1.0,-1.0); float e=uE;
  vec3 n=normalize(k.xyy*map(p+k.xyy*e).x + k.yyx*map(p+k.yyx*e).x + k.yxy*map(p+k.yxy*e).x + k.xxx*map(p+k.xxx*e).x);
  outColor=vec4(n, h.y);
}
'''.replace("PER", str(PER)).replace("CAN", str(CAN)).replace("TW", str(TW)).replace("TH", str(TH)) \
   .replace("(v/N)%N", f"(v/{N})%{N}").replace("v%N", f"v%{N}").replace("v/(N*N)", f"v/{N * N}")

PAGE = r'''<!doctype html><html><body><canvas id="c" width="4" height="4"></canvas><script>
const FS = __FS__, CAN = __CAN__, TW = __TW__, TH = __TH__, PER = __PER__;
let gl, pr;
const U = (n) => gl.getUniformLocation(pr, n);
window.init = function(){
  gl = document.getElementById('c').getContext('webgl2');
  if(!gl.getExtension('EXT_color_buffer_float')) return 'ERR no float render targets';
  const vs = gl.createShader(gl.VERTEX_SHADER);
  gl.shaderSource(vs, '#version 300 es\nin vec2 a; void main(){ gl_Position=vec4(a,0.0,1.0); }'); gl.compileShader(vs);
  const fs = gl.createShader(gl.FRAGMENT_SHADER); gl.shaderSource(fs, FS); gl.compileShader(fs);
  if(!gl.getShaderParameter(fs, gl.COMPILE_STATUS)) return 'ERR ' + gl.getShaderInfoLog(fs);
  pr = gl.createProgram(); gl.attachShader(pr, vs); gl.attachShader(pr, fs); gl.linkProgram(pr);
  if(!gl.getProgramParameter(pr, gl.LINK_STATUS)) return 'ERR ' + gl.getProgramInfoLog(pr);
  gl.useProgram(pr);
  const b = gl.createBuffer(); gl.bindBuffer(gl.ARRAY_BUFFER, b);
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1,-1,1,-1,-1,1,1,1]), gl.STATIC_DRAW);
  const loc = gl.getAttribLocation(pr, 'a'); gl.enableVertexAttribArray(loc); gl.vertexAttribPointer(loc, 2, gl.FLOAT, false, 0, 0);
  // the point list lives on texture unit 1, never on the unit of a render target (a feedback loop stops the draw)
  gl.activeTexture(gl.TEXTURE1); gl.bindTexture(gl.TEXTURE_2D, gl.createTexture());
  gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA32F, 1, 1, 0, gl.RGBA, gl.FLOAT, new Float32Array(4));
  gl.uniform1i(U('uPts'), 1); gl.activeTexture(gl.TEXTURE0);
  return 'ok';
};
function target(fmt, w, h){
  gl.activeTexture(gl.TEXTURE0);
  const t = gl.createTexture(); gl.bindTexture(gl.TEXTURE_2D, t); gl.texStorage2D(gl.TEXTURE_2D, 1, fmt, w, h);
  gl.bindTexture(gl.TEXTURE_2D, null);
  const f = gl.createFramebuffer(); gl.bindFramebuffer(gl.FRAMEBUFFER, f);
  gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, t, 0);
  gl.viewport(0, 0, w, h);
  return [f, t];
}
function draw(w, h, tw, th){                      // in tiles, finishing each, as the kit does
  gl.enable(gl.SCISSOR_TEST);
  for(let y = 0; y < h; y += th) for(let x = 0; x < w; x += tw){ gl.scissor(x, y, tw, th); gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4); gl.finish(); }
  gl.disable(gl.SCISSOR_TEST);
}
async function send(key, f, t, data){
  gl.deleteFramebuffer(f); gl.deleteTexture(t);
  await fetch('/data/' + key, {method: 'POST', body: data});
}
window.grid = async function(key, bases, h){
  const nb = bases.length / 3, rows = Math.ceil(nb / (CAN / TW)) * TH;
  const [f, t] = target(gl.RGBA8, CAN, rows);
  gl.uniform1i(U('uMode'), 0); gl.uniform1f(U('uH'), h);
  const all = new Float32Array(PER * 3); all.set(bases); gl.uniform3fv(U('uBase'), all);
  draw(CAN, rows, TW, TH);
  const buf = new Uint8Array(CAN * rows * 4); gl.readPixels(0, 0, CAN, rows, gl.RGBA, gl.UNSIGNED_BYTE, buf);
  await send(key, f, t, buf);
};
window.points = async function(key, mode, e){
  const pts = new Float32Array(await (await fetch('/pts')).arrayBuffer());
  const n = pts.length / 4, rows = Math.ceil(n / CAN);
  const [f, t] = target(gl.RGBA32F, CAN, rows);
  const padded = new Float32Array(CAN * rows * 4); padded.set(pts);
  const pt = gl.createTexture(); gl.activeTexture(gl.TEXTURE1); gl.bindTexture(gl.TEXTURE_2D, pt);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST);
  gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA32F, CAN, rows, 0, gl.RGBA, gl.FLOAT, padded); gl.activeTexture(gl.TEXTURE0);
  gl.bindFramebuffer(gl.FRAMEBUFFER, f); gl.viewport(0, 0, CAN, rows);
  gl.uniform1i(U('uMode'), mode); gl.uniform1i(U('uNPts'), n); gl.uniform1f(U('uE'), e);
  draw(CAN, rows, 512, 64);
  const buf = new Float32Array(CAN * rows * 4); gl.readPixels(0, 0, CAN, rows, gl.RGBA, gl.FLOAT, buf);
  gl.deleteTexture(pt);
  await send(key, f, t, new Uint8Array(buf.buffer, 0, n * 16));
};
window.bake = async function(key, w, rows, row0, lo, texel){
  const [f, t] = target(gl.RGBA32F, w, rows);
  gl.uniform1i(U('uMode'), 3); gl.uniform2f(U('uLo'), lo[0], lo[1]); gl.uniform1f(U('uTexel'), texel); gl.uniform1i(U('uRow0'), row0);
  draw(w, rows, 512, 64);
  const buf = new Float32Array(w * rows * 4); gl.readPixels(0, 0, w, rows, gl.RGBA, gl.FLOAT, buf);
  await send(key, f, t, buf);
};
</script></body></html>'''


class GPU:
    """A headless Chromium page that evaluates the scene's GLSL; results come back over a local HTTP server."""

    def __init__(self, kit, fragment_shader):
        self.kit, self.fs, self.store = kit, fragment_shader, {}

    async def __aenter__(self):
        from playwright.async_api import async_playwright
        store, page = self.store, (PAGE.replace("__FS__", json.dumps(self.fs)).replace("__CAN__", str(CAN))
                                   .replace("__TW__", str(TW)).replace("__TH__", str(TH)).replace("__PER__", str(PER)))

        class Handler(http.server.BaseHTTPRequestHandler):
            def log_message(self, *a):
                pass

            def do_GET(self):
                body = page.encode() if self.path == "/" else store.get("pts") if self.path == "/pts" else None
                self.send_response(200 if body is not None else 404)
                self.send_header("Content-Length", str(len(body or b"")))
                self.end_headers()
                self.wfile.write(body or b"")

            def do_POST(self):
                store[self.path.rsplit("/", 1)[-1]] = self.rfile.read(int(self.headers["Content-Length"]))
                self.send_response(200)
                self.send_header("Content-Length", "0")
                self.end_headers()

        self.srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        threading.Thread(target=self.srv.serve_forever, daemon=True).start()
        self.pw = await async_playwright().start()
        self.browser = await self.pw.chromium.launch(**self.kit.CHROME, args=["--no-sandbox", "--ignore-gpu-blocklist",
                                                                              "--no-proxy-server"])
        self.page = await self.browser.new_page()
        await self.page.goto(f"http://127.0.0.1:{self.srv.server_port}/")
        r = await self.page.evaluate("init()")
        if r != "ok":
            raise SystemExit(r[:4000])
        return self

    async def __aexit__(self, *exc):
        await self.browser.close()
        await self.pw.stop()
        self.srv.shutdown()

    async def points(self, pts, mode, e=0.0):
        """mode 1: (distance, material) at each point; mode 2: (normal, material)."""
        import numpy as np
        out = []
        for c in range(0, len(pts), CHUNK):
            p4 = np.zeros((len(pts[c:c + CHUNK]), 4), np.float32)
            p4[:, :3] = pts[c:c + CHUNK]
            self.store["pts"] = p4.tobytes()
            await self.page.evaluate("([k, m, e]) => points(k, m, e)", ["p", mode, e])
            out.append(np.frombuffer(self.store.pop("p"), np.float32).reshape(-1, 4))
        return np.concatenate(out) if out else np.zeros((0, 4), np.float32)

    async def grid(self, origins, h):
        """The distance on each brick's 64^3 grid, as [brick][x][y][z], in units of 8h (clamped to +-1)."""
        import numpy as np
        await self.page.evaluate("([k, b, h]) => grid(k, b, h)", ["g", origins.astype(np.float32).ravel().tolist(), h])
        raw = np.frombuffer(self.store.pop("g"), np.uint8).reshape(-1, CAN, 4)
        for j in range(len(origins)):
            r, c = divmod(j, CAN // TW)
            u = raw[r * TH:(r + 1) * TH, c * TW:(c + 1) * TW].reshape(-1, 2, 2).astype(np.uint32)
            d = (u[..., 0] * 256 + u[..., 1]).astype(np.float32) / 65535.0 * 2 - 1
            yield d.reshape(N, N, N).transpose(2, 1, 0)

    async def bake(self, lo, hi, texel):
        import numpy as np
        w, rows = int(math.ceil((hi[0] - lo[0]) / texel)), int(math.ceil((hi[1] - lo[1]) / texel))
        out = []
        for r0 in range(0, rows, 256):
            n = min(256, rows - r0)
            await self.page.evaluate("([k, w, n, r, lo, t]) => bake(k, w, n, r, lo, t)", ["b", w, n, r0, [float(x) for x in lo], float(texel)])
            out.append(np.frombuffer(self.store.pop("b"), np.float32).reshape(n, w, 4))
        return np.concatenate(out)            # row r is z = lo.z + (r + 0.5) * texel


# --- meshing -----------------------------------------------------------------------------------------------

async def mesh(gpu, name, sc, h):
    """Triangles of the whole scene: fine bricks (step h) around the objects, coarse ones on the bare platform."""
    import numpy as np
    from skimage.measure import marching_cubes
    hc = h * COARSE_K
    step = (N - 1) * hc
    halfw = sc["half"] * sc["w"] / sc["h"]
    lo = np.array([sc["target"][0] - halfw - 0.2, -0.6, -3.2]) - step     # a brick of margin all round
    hi = np.array([sc["target"][0] + halfw + 0.2, 3.6, 3.2]) + step
    nb = np.ceil((hi - lo) / step).astype(int)
    idx = np.stack(np.meshgrid(*[np.arange(k) for k in nb], indexing="ij"), -1).reshape(-1, 3)
    cd = await gpu.points(lo + idx * step + step / 2, 1)
    keep = np.abs(cd[:, 0]) < 0.866 * step * 1.3 + 2 * hc
    edge = ((idx == 0) | (idx == nb - 1)).any(1) & (np.abs(cd[:, 0]) < 0.866 * step)   # may hold the surface
    if edge.any():
        log(name, "WARNING: the surface reaches the edge of the meshed box")
    idx = idx[keep]
    # A brick is fine if anything but the platform (material 5) comes near it: probed on a lattice that reaches a
    # step past the brick's faces, so an object that only grazes a brick still makes it fine. Only the flat top
    # of the platform then crosses from fine bricks into coarse ones.
    L = 16
    s_ = step / L
    lat = (np.stack(np.meshgrid(*[np.arange(-1, L + 1)] * 3, indexing="ij"), -1).reshape(-1, 3) + 0.5) * s_
    fine = np.zeros(len(idx), bool)
    for c in range(0, len(idx), 256):
        pm = await gpu.points(((lo + idx[c:c + 256] * step)[:, None, :] + lat[None]).reshape(-1, 3), 1)
        pm = pm.reshape(len(idx[c:c + 256]), -1, 4)
        fine[c:c + 256] = ((np.abs(pm[..., 0]) < s_) & (np.abs(pm[..., 1] - 5.0) > 0.5)).any(1)
    # fine bricks: COARSE_K^3 per fine coarse brick, those the surface passes through
    sub = np.stack(np.meshgrid(*[np.arange(COARSE_K)] * 3, indexing="ij"), -1).reshape(-1, 3) * (N - 1) * h
    fo = ((lo + idx[fine] * step)[:, None, :] + sub[None]).reshape(-1, 3)
    fs = (N - 1) * h
    fc = await gpu.points(fo + fs / 2, 1)
    fo = fo[np.abs(fc[:, 0]) < 0.866 * fs * 1.3 + 2 * h]
    co = lo + idx[~fine] * step
    log(name, f"bricks: {len(co)} coarse ({hc * 1000:.1f} mm), {len(fo)} fine ({h * 1000:.1f} mm)")
    V, F, nv = [], [], 0
    for origins, g in ((co, hc), (fo, h)):
        for s in range(0, len(origins), PER):
            batch = origins[s:s + PER]
            j = 0
            async for vol in gpu.grid(batch, g):
                o = batch[j]
                j += 1
                if vol.min() >= 0 or vol.max() <= 0:
                    continue
                v, f, _, _ = marching_cubes(vol, 0.0, allow_degenerate=False)
                V.append(o + v * g)
                F.append(f + nv)
                nv += len(v)
            log(name, f"  {s + len(batch)} of {len(origins)} bricks at {g * 1000:.1f} mm, {nv} vertices")
    v, f = np.concatenate(V), np.concatenate(F)
    del V, F
    # weld the copies that neighbouring bricks make on their shared faces
    key = np.round(v / (h * 1e-3)).astype(np.int64)
    _, first, inv = np.unique(key, axis=0, return_index=True, return_inverse=True)
    v, f = v[first], inv.ravel()[f]
    f = f[(f[:, 0] != f[:, 1]) & (f[:, 1] != f[:, 2]) & (f[:, 0] != f[:, 2])]
    v, f = await refine(gpu, v, f, REFINE)
    nm = await gpu.points(v, 2, h * 0.2)
    fm = (await gpu.points(v[f].mean(axis=1), 1))[:, 1]
    # wind the faces so that they look the way the SDF's normals point (outwards)
    fn = np.cross(v[f[:, 1]] - v[f[:, 0]], v[f[:, 2]] - v[f[:, 0]])
    if np.einsum("ij,ij->i", fn, nm[f, :3].mean(1)).mean() < 0:
        f = f[:, [0, 2, 1]]
    fm = raised_green(v, f, np.round(fm).astype(np.uint8))
    log(name, f"mesh: {len(v)} vertices, {len(f)} faces")
    return v.astype(np.float32), f.astype(np.int32), nm[:, :3].astype(np.float32), fm


def raised_green(v, f, fm):
    """The kit's lit green (material 1) is paint on screens (eyes, icons, the lattice) and solid in raised parts
    such as the shield's check. Paint meets its neighbours on one smooth surface; a raised part meets them at a
    crease. The raised parts that do not sit on a screen (ink, material 3) become material 12: a green that is
    lit like the other parts and glows less, so that it keeps its form."""
    import numpy as np
    from scipy.sparse import coo_matrix
    from scipy.sparse.csgraph import connected_components
    near = np.zeros(len(v), bool)
    near[f[fm == 1].ravel()] = True
    sel = np.flatnonzero(near[f].any(1))                      # the green faces and the ring of faces round them
    if len(sel) == 0:
        return fm
    fs, ms = f[sel], fm[sel]
    fn = np.cross(v[fs[:, 1]] - v[fs[:, 0]], v[fs[:, 2]] - v[fs[:, 0]])
    fn /= np.maximum(np.linalg.norm(fn, axis=1, keepdims=True), 1e-20)
    e = np.concatenate([fs[:, [0, 1]], fs[:, [1, 2]], fs[:, [2, 0]]])
    key = np.minimum(e[:, 0], e[:, 1]).astype(np.int64) * len(v) + np.maximum(e[:, 0], e[:, 1])
    fi = np.tile(np.arange(len(fs)), 3)
    o = np.argsort(key, kind="stable")
    key, fi = key[o], fi[o]
    pair = key[1:] == key[:-1]
    a, b = fi[:-1][pair], fi[1:][pair]                       # faces that share an edge
    g = ms == 1
    inner = g[a] & g[b]
    n_comp, comp = connected_components(coo_matrix((np.ones(inner.sum()), (a[inner], b[inner])), shape=(len(fs),) * 2),
                                        directed=False)
    border = g[a] ^ g[b]
    ga = np.where(g[a[border]], a[border], b[border])         # the green face and its neighbour across the border
    nb = np.where(g[a[border]], b[border], a[border])
    angle = np.degrees(np.arccos(np.clip(np.einsum("ij,ij->i", fn[ga], fn[nb]), -1, 1)))
    raised = np.zeros(n_comp, bool)
    cg = comp[ga]
    for c in np.unique(cg):
        on = cg == c
        crease = np.percentile(angle[on], 90)
        screen = np.bincount(ms[nb[on]], minlength=16).argmax() == 3
        raised[c] = crease > 15 and not screen
    out = fm.copy()
    out[sel[g & raised[comp]]] = 12
    log(f"  green parts: {int(raised.sum())} raised of {len(np.unique(cg))}, {int((out == 12).sum())} faces")
    return out


async def refine(gpu, v, f, levels):
    """Split the faces where painted details meet (eyes, icons, text lines), so that their edges are not the
    grid's steps: each level halves the faces there, and splits their neighbours so that the mesh stays closed.
    The new vertices are edge midpoints, on the surface to well under a pixel at these grid sizes."""
    import numpy as np
    for level in range(levels):
        vm = np.round((await gpu.points(v, 1))[:, 1]).astype(np.int16)
        fc = np.round((await gpu.points(v[f].mean(axis=1), 1))[:, 1]).astype(np.int16)
        a, b, c = vm[f[:, 0]], vm[f[:, 1]], vm[f[:, 2]]
        mixed = (a != b) | (b != c) | (a != fc) | (b != fc) | (c != fc)
        if not mixed.any():
            break
        nv = len(v)
        ekey = lambda p, q: np.minimum(p, q).astype(np.int64) * nv + np.maximum(p, q)
        e = [ekey(f[:, i], f[:, (i + 1) % 3]) for i in range(3)]          # edge i runs from corner i to i+1
        split = np.unique(np.concatenate([x[mixed] for x in e]))
        mid = [np.searchsorted(split, x) for x in e]
        has = np.stack([(m < len(split)) & (split[np.minimum(m, len(split) - 1)] == x) for m, x in zip(mid, e)], 1)
        # a face with two split edges is split as if all three were, so the shapes stay sound
        three = has.sum(1) >= 2
        while True:
            extra = np.unique(np.concatenate([x[three & ~h] for x, h in zip(e, has.T)]))
            if len(extra) == 0:
                break
            split = np.union1d(split, extra)
            mid = [np.searchsorted(split, x) for x in e]
            has = np.stack([(m < len(split)) & (split[np.minimum(m, len(split) - 1)] == x) for m, x in zip(mid, e)], 1)
            three = has.sum(1) >= 2
        p0, p1 = split // nv, split % nv
        v = np.concatenate([v, (v[p0] + v[p1]) / 2])
        m = [nv + x for x in mid]
        out = [f[~has.any(1)]]
        t = three
        A, B, C = f[t, 0], f[t, 1], f[t, 2]
        ab, bc, ca = m[0][t], m[1][t], m[2][t]
        out += [np.stack(x, 1) for x in ((A, ab, ca), (ab, B, bc), (ca, bc, C), (ab, bc, ca))]
        one = has.sum(1) == 1
        for i in range(3):                                                 # one split edge: halve the face
            s = one & has[:, i]
            P, Q, R, M = f[s, i], f[s, (i + 1) % 3], f[s, (i + 2) % 3], m[i][s]
            out += [np.stack((P, M, R), 1), np.stack((M, Q, R), 1)]
        f = np.concatenate(out)
        log(f"  painted edges, level {level + 1}: {mixed.sum()} faces split, {len(f)} faces")
    return v, f


async def gpu_work(H, C, ISL, name, sc, h):
    """Mesh the scene and bake its lit lines, both from the scene's own GLSL."""
    import numpy as np
    key = "blender-" + name
    H.SC[key] = H.SHARED + C.OBJECTS + "#define TURN 0.0\n" + sc["glsl"]
    src = H.shader(key, sc["half"], sc["target"])
    assert src.endswith(H.TAIL2)
    async with GPU(H, src[:-len(H.TAIL2)] + MAIN) as gpu:
        v, f, n, fm = await mesh(gpu, name, sc, h)
        top = v[f[fm == 5].ravel()]
        lo, hi = top[:, [0, 2]].min(0) - 0.05, top[:, [0, 2]].max(0) + 0.05
        texel = max((hi[0] - lo[0]) / 8192, (hi[1] - lo[1]) / 8192, 0.0008)
        led = await gpu.bake(lo, hi, texel)
        log(name, f"lit lines: {led.shape[1]} x {led.shape[0]} texels of {texel * 1000:.2f} mm")
    return dict(v=v, f=f, n=n, fm=fm, led=led, led_lo=lo, led_hi=hi)


# --- Blender ---------------------------------------------------------------------------------------------

def srgb_to_linear(c):
    return tuple(x ** 2.2 for x in c)


ACC = srgb_to_linear((0.447, 0.894, 0.631))
RED = srgb_to_linear((1.0, 0.302, 0.302))


def nodes(idblock):
    """The node tree of a material or world (Blender 5 gives every new one a tree; older ones need use_nodes)."""
    if idblock.node_tree is None:
        idblock.use_nodes = True
    return idblock.node_tree


def blender_scene(name, sc, geo, k, samples, pitch):
    """Build the scene in Blender: the mesh, the kit's materials, lights, sky and camera."""
    import bpy
    import numpy as np
    from mathutils import Vector

    bpy.ops.wm.read_factory_settings(use_empty=True)
    scene = bpy.context.scene
    b = lambda p: (p[0], -p[2], p[1])                 # kit (y up) to Blender (z up)

    def glow(nt, strength, p):
        """The kit adds a part's own glow after its tone curve, so the picture pass leaves it out of what the
        camera sees (the emission pass has it); the light it casts on the parts near it stays, scaled by bounce."""
        cam = nt.nodes.new("ShaderNodeLightPath")
        off = nt.nodes.new("ShaderNodeMath"); off.operation = "SUBTRACT"; off.inputs[0].default_value = 1.0
        nt.links.new(cam.outputs["Is Camera Ray"], off.inputs[1])
        s_ = nt.nodes.new("ShaderNodeMath"); s_.operation = "MULTIPLY"; nt.links.new(off.outputs[0], s_.inputs[0])
        if isinstance(strength, float):
            s_.inputs[1].default_value = strength * LIGHT["bounce"]
        else:
            k_ = nt.nodes.new("ShaderNodeMath"); k_.operation = "MULTIPLY"; k_.inputs[1].default_value = LIGHT["bounce"]
            nt.links.new(strength, k_.inputs[0]); nt.links.new(k_.outputs[0], s_.inputs[1])
        nt.links.new(s_.outputs[0], p.inputs["Emission Strength"])

    def sdf_normal(nt, p):
        a = nt.nodes.new("ShaderNodeAttribute"); a.attribute_type = "GEOMETRY"; a.attribute_name = "sdf_normal"
        u = nt.nodes.new("ShaderNodeVectorMath"); u.operation = "NORMALIZE"
        nt.links.new(a.outputs["Vector"], u.inputs[0]); nt.links.new(u.outputs["Vector"], p.inputs["Normal"])

    def principled(label, base, rough=0.5, spec=0.5, em=(0, 0, 0), ems=0.0):
        m = bpy.data.materials.new(label)
        nt = nodes(m)
        p = nt.nodes["Principled BSDF"]
        sdf_normal(nt, p)
        p.inputs["Base Color"].default_value = (*base, 1)
        p.inputs["Roughness"].default_value = rough
        p.inputs["Specular IOR Level"].default_value = spec
        p.inputs["Emission Color"].default_value = (*em, 1)
        m["ems"] = ems
        if ems:
            glow(nt, float(ems), p)
        return m

    # the lit lines: R emission, G line mask, looked up by x and z in world space
    led = geo["led"]
    img = bpy.data.images.new("lit lines", led.shape[1], led.shape[0], alpha=True, float_buffer=True)
    img.colorspace_settings.name = "Non-Color"
    img.pixels.foreach_set(np.ascontiguousarray(led, np.float32).ravel())
    (x0, z0), (x1, z1) = geo["led_lo"], geo["led_hi"]

    def platform():
        m = bpy.data.materials.new("m5 platform")
        nt = nodes(m)
        N_, L_ = nt.nodes, nt.links
        N_.clear()
        g = N_.new("ShaderNodeNewGeometry")
        pos = N_.new("ShaderNodeSeparateXYZ"); L_.new(g.outputs["Position"], pos.inputs[0])
        u = N_.new("ShaderNodeMapRange"); u.inputs["From Min"].default_value = x0; u.inputs["From Max"].default_value = x1
        L_.new(pos.outputs["X"], u.inputs["Value"])
        v = N_.new("ShaderNodeMapRange"); v.inputs["From Min"].default_value = -z0; v.inputs["From Max"].default_value = -z1
        L_.new(pos.outputs["Y"], v.inputs["Value"])
        uv = N_.new("ShaderNodeCombineXYZ"); L_.new(u.outputs["Result"], uv.inputs["X"]); L_.new(v.outputs["Result"], uv.inputs["Y"])
        t = N_.new("ShaderNodeTexImage"); t.image = img; t.extension = "EXTEND"; t.interpolation = "Cubic"
        L_.new(uv.outputs[0], t.inputs["Vector"])
        ch = N_.new("ShaderNodeSeparateColor"); L_.new(t.outputs["Color"], ch.inputs[0])
        nrm = N_.new("ShaderNodeSeparateXYZ"); L_.new(g.outputs["Normal"], nrm.inputs[0])
        top = N_.new("ShaderNodeMath"); top.operation = "GREATER_THAN"; top.inputs[1].default_value = 0.8
        L_.new(nrm.outputs["Z"], top.inputs[0])
        em = N_.new("ShaderNodeMath"); em.operation = "MULTIPLY"; L_.new(ch.outputs["Red"], em.inputs[0]); L_.new(top.outputs[0], em.inputs[1])
        line = N_.new("ShaderNodeMath"); line.operation = "MULTIPLY"; L_.new(ch.outputs["Green"], line.inputs[0]); L_.new(top.outputs[0], line.inputs[1])
        # top: dark satin with the lines; sides a lighter grey, as the kit's matl() has them. The top is a fifth
        # darker than the kit's colour: the objects' light bouncing onto it would otherwise lift it above the kit's.
        side_top = N_.new("ShaderNodeMix"); side_top.data_type = "RGBA"
        side_top.inputs["A"].default_value = (*srgb_to_linear((0.245, 0.255, 0.285)), 1)
        side_top.inputs["B"].default_value = (*(c * 0.8 for c in srgb_to_linear((0.185, 0.195, 0.225))), 1)
        L_.new(top.outputs[0], side_top.inputs["Factor"])
        base = N_.new("ShaderNodeMix"); base.data_type = "RGBA"; base.inputs["B"].default_value = (0, 0, 0, 1)
        L_.new(side_top.outputs["Result"], base.inputs["A"]); L_.new(line.outputs[0], base.inputs["Factor"])
        rough = N_.new("ShaderNodeMix"); rough.data_type = "FLOAT"; rough.inputs["A"].default_value = 0.55
        rough.inputs["B"].default_value = 0.3; L_.new(top.outputs[0], rough.inputs["Factor"])
        p = N_.new("ShaderNodeBsdfPrincipled")
        sdf_normal(nt, p)
        L_.new(base.outputs["Result"], p.inputs["Base Color"]); L_.new(rough.outputs["Result"], p.inputs["Roughness"])
        # the top is glossy: a clear coat gives the soft mirror of what stands on it that the kit draws
        L_.new(top.outputs[0], p.inputs["Coat Weight"])
        p.inputs["Coat Roughness"].default_value = COAT["roughness"]
        p.inputs["Coat IOR"].default_value = COAT["ior"]
        p.inputs["Emission Color"].default_value = (*ACC, 1)
        glow(nt, em.outputs[0], p)
        out = N_.new("ShaderNodeOutputMaterial"); L_.new(p.outputs[0], out.inputs[0])
        # for the emission pass: the same lines, nothing else
        m["em"] = em.name
        return m

    # the kit's palette (its matl()); 12 is the raised green, lit and glowing (see raised_green)
    mats = {
        1: principled("m1 lit green", (0, 0, 0), 0.5, 0.0, ACC, 1.0),
        2: principled("m2 white", srgb_to_linear((0.955, 0.952, 0.935)), 0.48, 0.35),
        3: principled("m3 ink", srgb_to_linear((0.125, 0.14, 0.17)), 0.22, 0.25),
        4: principled("m4 lit red", (0, 0, 0), 0.5, 0.0, RED, 1.0),
        5: platform(),
        6: principled("m6 dark", srgb_to_linear((0.265, 0.275, 0.305)), 0.5, 0.4),
        7: principled("m7 deep green", srgb_to_linear((0.16, 0.50, 0.35)), 0.5),
        8: principled("m8 grey", srgb_to_linear((0.21, 0.22, 0.25)), 0.5, 0.35),
        9: principled("m9 paper", srgb_to_linear((0.98, 0.98, 0.97)), 0.6, 0.2, (1, 1, 1), 0.42),
        10: principled("m10 green", tuple(c * 0.95 for c in ACC), 0.45, 0.35, ACC, 0.05),
        11: principled("m11 red", tuple(c * 0.95 for c in RED), 0.45, 0.35, RED, 0.09),
        12: principled("m12 raised green", tuple(c * 0.45 for c in ACC), 0.5, 0.15, ACC, RAISED_GLOW),
    }

    v, f, n, fm = geo["v"], geo["f"], geo["n"], geo["fm"]
    me = bpy.data.meshes.new(name)
    me.vertices.add(len(v))
    me.vertices.foreach_set("co", np.stack([v[:, 0], -v[:, 2], v[:, 1]], 1).ravel())
    me.loops.add(len(f) * 3)
    me.loops.foreach_set("vertex_index", f.ravel())
    me.polygons.add(len(f))
    me.polygons.foreach_set("loop_start", np.arange(0, len(f) * 3, 3, dtype=np.int32))
    ids = sorted(int(i) for i in np.unique(fm))
    lut = np.zeros(256, np.int32)
    for slot, i in enumerate(ids):
        me.materials.append(mats.get(i, mats[2]))
        lut[i] = slot
    me.polygons.foreach_set("material_index", lut[fm])
    me.update(calc_edges=True)
    me.shade_smooth()
    # The SDF's normals, as an attribute that every material reads: custom split normals would cost a normal per
    # corner, in Blender and again in Cycles, which a 4K scene of 20 million faces cannot spare.
    me.attributes.new("sdf_normal", "FLOAT_VECTOR", "POINT").data.foreach_set(
        "vector", np.stack([n[:, 0], -n[:, 2], n[:, 1]], 1).ravel())
    ob = bpy.data.objects.new(name, me)
    scene.collection.objects.link(ob)

    def sun(label, toward, colour, strength, angle, shadow=True):
        lt = bpy.data.lights.new(label, "SUN")
        lt.color, lt.energy, lt.angle = colour, strength, math.radians(angle)
        lt.use_shadow = shadow
        o = bpy.data.objects.new(label, lt)
        scene.collection.objects.link(o)
        o.rotation_euler = (-Vector(b(toward))).normalized().to_track_quat("-Z", "Y").to_euler()
        return o

    # the kit's key (upper front left), cool fill (right, no shadow) and rim (behind)
    lights = [sun("key", (-0.4690, 0.7504, 0.4658), KEY_COLOUR, LIGHT["key"], 9.0),
              sun("fill", (0.7540, 0.3016, 0.5831), (0.48, 0.57, 0.74), LIGHT["fill"], 20.0, shadow=False),
              sun("rim", (0.25, 0.55, -0.80), (0.62, 0.72, 0.88), LIGHT["rim"], 12.0)]
    # the kit's ambient: dark below, a cool grey above
    world = bpy.data.worlds.new("sky")
    scene.world = world
    nt = nodes(world)
    bg = nt.nodes["Background"]
    tc = nt.nodes.new("ShaderNodeTexCoord")
    sp = nt.nodes.new("ShaderNodeSeparateXYZ"); nt.links.new(tc.outputs["Generated"], sp.inputs[0])
    mr = nt.nodes.new("ShaderNodeMapRange"); mr.inputs["From Min"].default_value = -1.0
    nt.links.new(sp.outputs["Z"], mr.inputs["Value"])
    ramp = nt.nodes.new("ShaderNodeValToRGB")
    ramp.color_ramp.elements[0].color = (0.12, 0.15, 0.16, 1)
    ramp.color_ramp.elements[1].color = (0.33, 0.36, 0.42, 1)
    nt.links.new(mr.outputs["Result"], ramp.inputs["Fac"]); nt.links.new(ramp.outputs["Color"], bg.inputs["Color"])
    bg.inputs["Strength"].default_value = LIGHT["world"]
    # only light: the kit's highlights come from its key light, and its glossy floor mirrors the objects, not the sky
    world.cycles_visibility.glossy = False

    # the kit's camera: orthographic, 30 degrees down, looking towards -z
    w, h = int(sc["w"] * k), int(sc["h"] * k)
    cam = bpy.data.cameras.new("camera")
    cam.type = "ORTHO"
    cam.ortho_scale = 2 * sc["half"] * max(w, h) / h
    cam.clip_end = 100
    co = bpy.data.objects.new("camera", cam)
    scene.collection.objects.link(co)
    scene.camera = co
    fwd = Vector(b((0.0, -math.sin(pitch), -math.cos(pitch))))
    co.location = Vector(b(sc["target"])) - fwd * 20.0
    co.rotation_euler = (math.pi / 2 - pitch, 0, 0)

    r = scene.render
    r.engine = "CYCLES"
    scene.cycles.device = "CPU"
    r.resolution_x, r.resolution_y, r.resolution_percentage = w, h, 100
    r.film_transparent = True
    r.image_settings.file_format = "OPEN_EXR"               # linear light: the kit's tone curve comes after
    r.image_settings.color_mode = "RGBA"
    r.image_settings.color_depth = "32"
    scene.view_settings.view_transform = "Standard"
    scene.cycles.samples = samples
    scene.cycles.use_adaptive_sampling = True
    scene.cycles.debug_use_compact_bvh = True               # less memory, a little slower
    scene.cycles.adaptive_threshold = 0.01
    return dict(scene=scene, mats=mats, lights=lights, world=bg, mesh=me)


def render_pass(state, path, beauty):
    """The picture (beauty), lit but without the parts' own glow, or the emission pass: every surface shows only its
    own light, as the kit's uMode 1. Both are linear and premultiplied by alpha."""
    import bpy
    import numpy as np
    scene = state["scene"]
    if beauty:
        scene.cycles.use_denoising = True
        scene.cycles.denoiser = "OPENIMAGEDENOISE"
        scene.cycles.max_bounces, scene.cycles.diffuse_bounces, scene.cycles.glossy_bounces = 8, 2, 4
    else:
        for m in state["mats"].values():
            nt = nodes(m)
            out = next(x for x in nt.nodes if x.type == "OUTPUT_MATERIAL")
            e = nt.nodes.new("ShaderNodeEmission")
            if "em" in m:                               # the platform: its lit lines
                e.inputs["Color"].default_value = (*ACC, 1)
                nt.links.new(nt.nodes[m["em"]].outputs[0], e.inputs["Strength"])
            else:
                e.inputs["Color"].default_value = nt.nodes["Principled BSDF"].inputs["Emission Color"].default_value
                e.inputs["Strength"].default_value = m["ems"]
            nt.links.new(e.outputs[0], out.inputs[0])
        for o in state["lights"]:
            o.hide_render = True
        state["world"].inputs["Strength"].default_value = 0.0
        scene.cycles.samples = 16
        scene.cycles.use_denoising = False
        scene.cycles.max_bounces = 0
    scene.render.filepath = str(path)
    t = time.time()
    bpy.ops.render.render(write_still=True)
    log(f"  {'picture' if beauty else 'emission'}: {scene.render.resolution_x} x {scene.render.resolution_y}, "
        f"{scene.cycles.samples} samples, {time.time() - t:.0f} s")
    im = bpy.data.images.load(str(path))
    w, h = im.size
    px = np.empty(w * h * 4, np.float32)
    im.pixels.foreach_get(px)
    bpy.data.images.remove(im)
    return px.reshape(h, w, 4)[::-1].copy()                # top row first


# --- the whole run -----------------------------------------------------------------------------------------

def kit_look(lit, em):
    """The kit's own shading: its tone curve on the light, then the parts' glow on top (hitl3d's TAIL2), as the
    colour and emission images that its post() takes: straight colour, gamma 2.2, with alpha."""
    import numpy as np
    a, ae = lit[..., 3:4], em[..., 3:4]
    light = np.where(a > 1e-4, lit[..., :3] / np.maximum(a, 1e-4), 0) * LIGHT["exposure"]
    glow = np.where(ae > 1e-4, em[..., :3] / np.maximum(ae, 1e-4), 0)
    col = np.clip(1 - np.exp(-light * 1.7) + glow, 0, 1) ** (1 / 2.2)
    return (np.concatenate([col, np.clip(a, 0, 1)], 2).astype(np.float32),
            np.concatenate([np.clip(glow, 0, 1) ** (1 / 2.2), np.clip(ae, 0, 1)], 2).astype(np.float32))


def finish(H, name, sc, k, col, em, out, stem):
    """The kit's glow (its post()), then scene3d.py's crop and anchors."""
    import numpy as np
    from PIL import Image
    w, h = int(sc["w"] * k), int(sc["h"] * k)
    res = H.post(col, em, w / 2000)
    ys, xs = np.where(res[..., 3] > 6)
    pad = int(10 * k)
    x0, y0 = max(xs.min() - pad, 0), max(ys.min() - pad, 0)
    x1, y1 = min(xs.max() + pad + 1, w), min(ys.max() + pad + 1, h)
    if xs.min() < 2 or ys.min() < 2 or xs.max() > w - 3 or ys.max() > h - 3:
        log(name, "WARNING: the picture touches the edge of the render", xs.min(), ys.min(), xs.max(), ys.max())
    im = Image.fromarray(res, "RGBA").crop((x0, y0, x1, y1))
    at = {}
    for part, pt in sc["parts"].items():
        px, py = scene3d.project(H, pt, w, h, sc["half"], sc["target"])
        at[part] = [round((px - x0) / (x1 - x0) * 100, 2), round((py - y0) / (y1 - y0) * 100, 2)]
    im.save(out / f"{stem}.webp", "WEBP", quality=92, method=6)
    im.save(out / f"{stem}.png", optimize=True)
    (out / f"{stem}.json").write_text(json.dumps({"size": im.size, "at": at}, indent=1) + "\n")
    log(name, "size", im.size, "anchors", json.dumps(at))


def render(kit, name, quick, out):
    sys.path.insert(0, str(kit))
    H = importlib.import_module("hitl3d")
    C = importlib.import_module("crypto3d")
    ISL = importlib.import_module("island")
    out.mkdir(parents=True, exist_ok=True)
    k, samples = (0.5, 32) if quick else (1.0, SAMPLES)
    t0 = time.time()
    sc = scene3d.scenes()[name]
    geo = asyncio.run(gpu_work(H, C, ISL, name, sc, GRID[name] * (2 if quick else 1)))
    state = blender_scene(name, sc, geo, k, samples, H.PITCH)
    del geo
    with tempfile.TemporaryDirectory() as tmp:
        lit = render_pass(state, pathlib.Path(tmp) / "picture.exr", True)
        em = render_pass(state, pathlib.Path(tmp) / "emission.exr", False)
    finish(H, name, sc, k, *kit_look(lit, em), out, name + ("-quick" if quick else ""))
    log(name, f"done in {(time.time() - t0) / 60:.1f} min")


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("step", choices=["render"])
    ap.add_argument("names", nargs="*", default=["overview", "footer"], help="overview, footer (default: both)")
    ap.add_argument("--kit", default=os.environ.get("SOLEEX_3D_KIT"), help="the Soleex 3D kit's tools folder")
    ap.add_argument("--quick", action="store_true", help="half size, 32 samples, written as <name>-quick")
    ap.add_argument("--out", default=str(HERE / "renders"), help="where to write (default: renders/ here)")
    args = ap.parse_args()
    if not args.kit:
        ap.error("render needs the kit: --kit PATH or SOLEEX_3D_KIT")
    for name in args.names:
        if name not in GRID:
            ap.error(f"no scene {name!r}: the scenes are {', '.join(GRID)}")
    kit, out = pathlib.Path(args.kit).resolve(), pathlib.Path(args.out).resolve()
    if len(args.names) == 1:
        render(kit, args.names[0], args.quick, out)
        return
    # each scene in a process of its own, so that all the memory of one is free for the next
    for name in args.names:
        subprocess.run([sys.executable, str(pathlib.Path(__file__).resolve()), "render", name, "--kit", str(kit),
                        "--out", str(out)] + (["--quick"] if args.quick else []), check=True)


if __name__ == "__main__":
    main()
