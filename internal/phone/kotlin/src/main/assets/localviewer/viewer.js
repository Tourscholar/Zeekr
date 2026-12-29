'use strict';

function check(ok) {
  if (!ok) throw new Error('Unsupported GLB');
}
function uint(n) {
  check(Number.isSafeInteger(n) && n >= 0);
  return n;
}
function at(list, i) {
  check(uint(i) < list.length);
  return list[i];
}

// Bound decoded pixels before the browser creates a bitmap.
function dimensions(data, mime) {
  if (mime === 'image/png') {
    check(data.getUint32(0) === 0x89504e47 && data.getUint32(4) === 0x0d0a1a0a &&
      data.getUint32(12) === 0x49484452);
    return [data.getUint32(16), data.getUint32(20)];
  }
  check(mime === 'image/jpeg' && data.getUint16(0) === 0xffd8);
  for (let i = 2; i < data.byteLength;) {
    check(data.getUint8(i++) === 255);
    while (data.getUint8(i) === 255) i++;
    const marker = data.getUint8(i++);
    const size = data.getUint16(i);
    check(size >= 2 && i + size <= data.byteLength && marker !== 0xda);
    if ([0xc0, 0xc1, 0xc2].includes(marker)) {
      check(size >= 8);
      return [data.getUint16(i + 5), data.getUint16(i + 3)];
    }
    check(marker >= 0xe0 || [0xdb, 0xc4, 0xdd].includes(marker));
    i += size;
  }
  check(false);
}

function validate(bytes) {
  const data = new DataView(bytes);
  const word = i => data.getUint32(i, true);
  check(word(0) === 0x46546c67 && word(4) === 2 && word(8) === bytes.byteLength);
  const size = word(12), bin = size + 28;
  check(size <= 4 * 1024 * 1024 && size % 4 === 0 && word(16) === 0x4e4f534a);
  check(word(bin - 4) === 0x004e4942 && bin + word(bin - 8) === bytes.byteLength && bytes.byteLength % 4 === 0);
  const json = JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(new Uint8Array(bytes, 20, size)));
  const allowed = ['KHR_materials_unlit', 'KHR_materials_clearcoat', 'KHR_materials_ior',
    'KHR_materials_specular', 'KHR_materials_emissive_strength', 'KHR_texture_transform', 'KHR_mesh_quantization'];
  function inspect(value, depth) {
    check(depth < 40);
    if (typeof value === 'number') check(Number.isFinite(value));
    if (!value || typeof value !== 'object') return;
    if ('extensions' in value) check(Object.keys(value.extensions).every(key => allowed.includes(key)));
    for (const key of Object.keys(value)) {
      check(!['uri', '__proto__', 'constructor', 'prototype', 'sparse', 'targets'].includes(key));
      inspect(value[key], depth + 1);
    }
  }
  inspect(json, 0);
  check(json.asset.version === '2.0' && json.buffers.length === 1);
  for (const key of ['extensionsUsed', 'extensionsRequired']) {
    check((json[key] || []).every(name => allowed.includes(name)));
  }
  const length = uint(json.buffers[0].byteLength);
  check(bytes.byteLength - bin - length >= 0 && bytes.byteLength - bin - length <= 3);
  for (const [name, limit] of Object.entries({buffers:1, bufferViews:16384, accessors:16384,
    meshes:4096, nodes:8192, scenes:16, images:64, textures:64, materials:512, skins:0, animations:0})) {
    const list = json[name] ?? [];
    check(Array.isArray(list) && list.length <= limit);
  }
  let allocated = 0, pixels = 0;
  for (const v of json.bufferViews) {
    check(v.buffer === 0 && uint(v.byteOffset ?? 0) + uint(v.byteLength) <= length);
    allocated += v.byteLength;
    check(allocated <= 80 * 1024 * 1024);
  }
  for (const a of json.accessors) {
    const v = at(json.bufferViews, a.bufferView);
    const width = ({SCALAR:1,VEC2:2,VEC3:3,VEC4:4})[a.type] *
      ({5120:1,5121:1,5122:2,5123:2,5125:4,5126:4})[a.componentType];
    const stride = uint(v.byteStride ?? width);
    check(stride >= width && stride <= 252 && uint(a.count) > 0 && a.count <= 6000000);
    check(uint(a.byteOffset ?? 0) + stride * (a.count - 1) + width <= v.byteLength);
  }
  for (const image of json.images || []) {
    const v = at(json.bufferViews, image.bufferView);
    check(v.byteLength <= 16 * 1024 * 1024);
    const [w,h] = dimensions(new DataView(bytes, bin + (v.byteOffset || 0), v.byteLength), image.mimeType);
    pixels += w * h;
    check(w && h && w <= 4096 && h <= 4096 && pixels <= 24 * 1024 * 1024);
  }
  for (const texture of json.textures || []) at(json.images, texture.source);

  // Count instantiated geometry, including repeated meshes. Reject cycles and shared nodes.
  let draws = 0, vertices = 0, elements = 0;
  const seen = new Set();
  function visit(index, depth) {
    check(depth <= 96 && !seen.has(index));
    seen.add(index);
    const node = at(json.nodes, index);
    if (node.mesh !== undefined) {
      for (const p of at(json.meshes, node.mesh).primitives) {
        check(++draws <= 4096 && (p.mode ?? 4) === 4);
        const position = at(json.accessors, p.attributes.POSITION);
        check(position.type === 'VEC3');
        for (const id of Object.values(p.attributes)) check(at(json.accessors, id).count === position.count);
        vertices += position.count;
        const indices = p.indices === undefined ? null : at(json.accessors, p.indices);
        if (indices) check(indices.type === 'SCALAR' && [5121,5123,5125].includes(indices.componentType));
        elements += (indices || position).count;
        check(vertices <= 3000000 && elements <= 6000000);
      }
    }
    for (const child of node.children || []) visit(child, depth + 1);
  }
  at(json.scenes, json.scene ?? 0);
  for (const scene of json.scenes) for (const index of scene.nodes) visit(index, 0);
  check(draws > 0);
}

async function start() {
  const canvas = document.querySelector('canvas');
  const context = canvas.getContext('webgl2', { antialias: true, alpha: false });
  if (!context) { window.modelStatus = -2; return; }
  const response = await fetch('/model.glb', { cache: 'no-store', credentials: 'omit', redirect: 'error' });
  check(response.ok);
  const bytes = await response.arrayBuffer();
  validate(bytes);
  const loader = new Three.GLTFLoader();
  const { scene: model } = await loader.parseAsync(bytes, '');
  const box = new Three.Box3().setFromObject(model, true);
  const size = box.getSize(new Three.Vector3());
  const radius = size.length() / 2;
  check(Number.isFinite(radius) && radius > 0);
  model.position.sub(box.getCenter(new Three.Vector3()));
  // Official-model paint is metallic 0.5 with no environment map in
  // this viewer, so light colours (e.g. morning-mist beige) render
  // near black. Drop paint metalness so diffuse light shows the
  // actual colour; keep clearcoat for the glossy highlight.
  model.traverse(node => {
    if (!node.isMesh) return;
    for (const mat of [].concat(node.material || [])) {
      if (/^car_paint_/.test(mat.name || '')) {
        mat.metalness = 0;
        mat.roughness = Math.max(mat.roughness || 0, 0.38);
      }
    }
  });
  const scene = new Three.Scene();
  // Showroom stage: seamless ground disc with a real contact shadow, so the
  // car sits on the page instead of floating over a CSS ellipse.
  const groundY = -size.y / 2;
  const disc = (rx, rz, color, peak) => {
    const geo = new Three.PlaneGeometry(2, 2, 48, 48);
    const pos = geo.attributes.position, rgba = [];
    const c = new Three.Color(color);
    for (let i = 0; i < pos.count; i++) {
      const d = Math.min(1, Math.hypot(pos.getX(i), pos.getY(i)));
      const a = peak * Math.pow(1 - d * d, 1.6);
      rgba.push(c.r, c.g, c.b, a);
    }
    geo.setAttribute('color', new Three.BufferAttribute(new Float32Array(rgba), 4));
    const mat = new Three.MeshStandardMaterial({
      vertexColors: true, transparent: true, roughness: 1, metalness: 0,
      depthWrite: false,
    });
    const mesh = new Three.Mesh(geo, mat);
    mesh.rotation.x = -Math.PI / 2;
    mesh.scale.set(rx, rz, 1);
    mesh.position.y = groundY;
    mesh.receiveShadow = true;
    return mesh;
  };
  const carLength = Math.max(size.x, size.z), carWidth = Math.min(size.x, size.z);
  const alongX = size.x >= size.z;
  const glow = disc(alongX ? carLength * 0.78 : carWidth * 1.15,
    alongX ? carWidth * 1.15 : carLength * 0.78, 0xffffff, 0.85);
  glow.position.y = groundY - radius * 0.002;
  scene.add(glow);
  model.traverse(node => { if (node.isMesh) node.castShadow = true; });
  scene.add(model, new Three.HemisphereLight(0xffffff, 0xd8d2c8, 2.7), new Three.AmbientLight(0xffffff, 0.55));
  const key = new Three.DirectionalLight(0xffffff, 2.35);
  key.position.set(radius * 1.4, radius * 2.2, radius * 0.9);
  key.castShadow = true;
  key.shadow.mapSize.set(2048, 2048);
  key.shadow.camera.left = -radius * 1.25;
  key.shadow.camera.right = radius * 1.25;
  key.shadow.camera.top = radius * 1.25;
  key.shadow.camera.bottom = -radius * 1.25;
  key.shadow.camera.near = radius * 0.2;
  key.shadow.camera.far = radius * 6;
  key.shadow.bias = -0.0002;
  key.shadow.normalBias = radius * 0.008;
  key.shadow.radius = 6;
  scene.add(key);
  for (const [x,y,z] of [[-3,2,-4], [0,1,5], [3,1,4], [-3,1,4]]) {
    const fill = new Three.DirectionalLight(0xfff4e6, 1.35);
    fill.position.set(x * radius, y * radius, z * radius);
    scene.add(fill);
  }
  const renderer = new Three.WebGLRenderer({ canvas, context, alpha: false });
  renderer.setClearColor(0xffffff, 1);
  renderer.shadowMap.enabled = true;
  renderer.shadowMap.type = 2; // PCFSoftShadowMap
  renderer.toneMapping = Three.ACESFilmicToneMapping;
  renderer.toneMappingExposure = 1.32;
  renderer.setPixelRatio(Math.min(devicePixelRatio, 2));
  const camera = new Three.PerspectiveCamera(38, 1, radius / 1000, radius * 150);
  const controls = new Three.OrbitControls(camera, canvas);
  // OrbitControls forces touch-action:none; restore pan-y so vertical
  // swipes belong to the page scroll instead of fighting the model.
  canvas.style.touchAction = 'pan-y';
  controls.enablePan = false;
  controls.rotateSpeed = 0.55;
  // Lock the polar angle to the reset-view tilt: horizontal drags orbit
  // the car, vertical drags can never nod it up and down while scrolling.
  const polar = Math.acos(0.51 / Math.hypot(1.18, 0.51, 1.65));
  controls.minPolarAngle = polar;
  controls.maxPolarAngle = polar;
  controls.minDistance = radius * 1.26;
  controls.maxDistance = radius * 6;
  const render = () => renderer.render(scene, camera);
  controls.addEventListener('change', render);
  window.resetView = () => {
    camera.position.set(1.18, 0.51, -1.65).setLength(0.94 * radius / Math.sin(17 * Math.PI / 180));
    controls.target.set(0,0,0);
    controls.update();
    render();
  };
  let sized = false;
  function resize() {
    const w = Math.max(1, canvas.clientWidth), h = Math.max(1, canvas.clientHeight);
    renderer.setSize(w,h,false);
    camera.aspect = w / h;
    camera.fov = Math.atan(Math.tan(17 * Math.PI / 180) / Math.min(camera.aspect, 2.55)) * 360 / Math.PI;
    camera.updateProjectionMatrix();
    // Only frame the car once. The host may resize this view while the
    // page scrolls; resetting the camera then makes the model jump.
    if (!sized) { sized = true; window.resetView(); } else { render(); }
  }
  let downX = 0, downY = 0, lastTap = 0;
  canvas.addEventListener('pointerdown', e => { downX = e.clientX; downY = e.clientY; });
  canvas.addEventListener('pointerup', e => {
    if (Math.hypot(e.clientX - downX, e.clientY - downY) > 10) return;
    const now = performance.now();
    if (now - lastTap < 320) {
      window.resetView();
      lastTap = 0;
    } else {
      lastTap = now;
    }
  });

  // Dynamic doors: models with independent Door_* nodes (7X verified:
  // Door_LF/RF/LB/RB + Glass_* sharing the hinge pivot) rotate around
  // the hinge Y axis. Front of car is -Z, doors extend +Z from the
  // hinge, so left doors open with negative Y rotation, right positive.
  const doorNodes = {};
  const doorBase = {}; // canonical base Y angle (0 or pi) per node
  model.traverse(node => {
    if (!/^(Door|Glass)_(LF|RF|LB|RB)$/.test(node.name)) return;
    // Glass that is a child of a door follows it; never rotate twice.
    if (node.name.startsWith('Glass_')) {
      let p = node.parent, underDoor = false;
      while (p) { if (/^Door_/.test(p.name || '')) { underDoor = true; break; } p = p.parent; }
      if (underDoor) return;
    }
    doorNodes[node.name] = node;
    const q = node.quaternion;
    doorBase[node.name] = Math.round(2 * Math.atan2(q.y, q.w) / Math.PI) * Math.PI;
  });
  const relAngle = (name, qy, qw) => {
    let a = 2 * Math.atan2(qy, qw) - (doorBase[name] || 0);
    while (a > Math.PI) a -= 2 * Math.PI;
    while (a < -Math.PI) a += 2 * Math.PI;
    return a;
  };
  const doorTarget = { LF: 0, RF: 0, LB: 0, RB: 0 };
  const doorAngle = { LF: 0, RF: 0, LB: 0, RB: 0 };
  const OPEN = 0.72; // ~41 degrees
  let doorAnimating = false;
  const doorStep = () => {
    let moving = false;
    for (const k of Object.keys(doorTarget)) {
      const d = doorTarget[k] - doorAngle[k];
      if (Math.abs(d) > 0.002) { doorAngle[k] += d * 0.16; moving = true; }
      else doorAngle[k] = doorTarget[k];
      for (const part of ['Door_', 'Glass_']) {
        const n = doorNodes[part + k];
        if (n) {
          const total = (doorBase[part + k] || 0) + doorAngle[k];
          n.quaternion.set(0, Math.sin(total / 2), 0, Math.cos(total / 2));
        }
      }
    }
    render();
    if (moving) requestAnimationFrame(doorStep);
    else doorAnimating = false;
  };
  window.setDoorState = state => {
    try {
      const s = typeof state === 'string' ? JSON.parse(state) : state;
      doorTarget.LF = s.fl ? -OPEN : 0;
      doorTarget.RF = s.fr ? OPEN : 0;
      doorTarget.LB = s.rl ? -OPEN : 0;
      doorTarget.RB = s.rr ? OPEN : 0;
      if (!doorAnimating) { doorAnimating = true; requestAnimationFrame(doorStep); }
    } catch (e) { /* keep current pose */ }
  };


  // Door state arrives as node rotations inside model.glb (Go
  // rewrites the installed file after each status refresh; the host
  // intercept serves the current file). Poll it, animate to the new
  // angles, and reload if the model itself changed (001 <-> 7X).
  for (const k of Object.keys(doorTarget)) {
    const n = doorNodes['Door_' + k];
    if (n) doorAngle[k] = doorTarget[k] = relAngle('Door_' + k, n.quaternion.y, n.quaternion.w);
  }
  const nodeSignature = Object.keys(doorNodes).sort().join(',');
  let polling = false;
  setInterval(async () => {
    if (polling) return;
    polling = true;
    try {
      const r = await fetch('/model.glb', { cache: 'no-store', credentials: 'omit' });
      if (!r.ok) return;
      const buf = await r.arrayBuffer();
      const dv = new DataView(buf);
      const jsonLen = dv.getUint32(12, true);
      const doc = JSON.parse(new TextDecoder().decode(new Uint8Array(buf, 20, jsonLen)));
      const names = (doc.nodes || []).map(n => n.name || '');
      const sig = names.filter(n => /^(Door|Glass)_(LF|RF|LB|RB)$/.test(n)).sort().join(',');
      if (sig !== nodeSignature && sig !== '') { location.reload(); return; }
      let changed = false;
      for (const n of doc.nodes || []) {
        const m = /^Door_(LF|RF|LB|RB)$/.exec(n.name || '');
        if (!m || !Array.isArray(n.rotation)) continue;
        const angle = relAngle(n.name, n.rotation[1] || 0, n.rotation[3] ?? 1);
        if (Math.abs(angle - doorTarget[m[1]]) > 0.01) { doorTarget[m[1]] = angle; changed = true; }
      }
      if (changed && !doorAnimating) { doorAnimating = true; requestAnimationFrame(doorStep); }
    } catch (e) { /* keep current pose */ }
    finally { polling = false; }
  }, 2500);

  addEventListener('resize', resize);
  resize();
  check(!context.isContextLost() && renderer.info.render.triangles > 0);
  // First frame is already rendered; fade the canvas in over the white
  // page instead of showing its opaque black buffer during load.
  canvas.classList.add('ready');
  window.modelStatus = 1;
}
start().catch(() => { window.modelStatus = -1; });
