import React from 'react';
import * as THREE from 'three';
import type { NodeStatus, WireMessage } from '../types/run';
import { useThemeStore } from '../store/themeStore';

interface NetworkTopology3DProps {
  nodeStatuses: Record<string, NodeStatus>;
  messages?: WireMessage[];
}

// Bauhaus palette, flat: MeshBasicMaterial takes no lighting, so every face
// renders as one solid block of colour exactly like the 2D surfaces. Depth
// comes from the black wireframe edges, not from shading — the same rule the
// rest of the system follows (borders and offsets, never gradients).
const roleColor: Record<string, number> = {
  follower: 0x0055ff,
  candidate: 0xe63b2e,
  leader: 0xffcc00,
  unknown: 0xd6d1c9
};
// Structural colour is themed: --ink is near-black in light and near-white
// in dark. Hardcoding it made every edge and cube outline invisible against
// the dark surface. Read the live token instead.
function themedInk(): number {
  const v = getComputedStyle(document.documentElement).getPropertyValue('--ink').trim();
  const parsed = parseInt(v.replace('#', ''), 16);
  return Number.isNaN(parsed) ? 0x1a1a1a : parsed;
}

function labelColors(): { bg: string; fg: string } {
  const css = getComputedStyle(document.documentElement);
  return {
    bg: css.getPropertyValue('--ink').trim() || '#1a1a1a',
    fg: css.getPropertyValue('--paper').trim() || '#f5f0e8'
  };
}

// Message colour encodes what the packet is doing, using the same semantics
// as everything else: yellow = leadership, blue = replication, red = refusal.
const msgColor: Record<string, number> = {
  RequestVote: 0xe63b2e,
  VoteResp: 0xffcc00,
  AppendEntries: 0x0055ff,
  AppendResp: 0x00a06a,
  InstallSnapshot: 0x8b5cf6
};

const PACKET_MS = 900;

interface Packet {
  mesh: THREE.Mesh;
  from: THREE.Vector3;
  to: THREE.Vector3;
  born: number;
}

/** Draws a node label into a sprite, so ids are readable without a DOM overlay. */
function makeLabel(text: string): THREE.Sprite {
  const { bg, fg } = labelColors();
  const canvas = document.createElement('canvas');
  canvas.width = 128;
  canvas.height = 64;
  const ctx = canvas.getContext('2d')!;
  ctx.fillStyle = bg;
  ctx.fillRect(0, 0, 128, 64);
  ctx.fillStyle = fg;
  ctx.font = 'bold 40px "JetBrains Mono", monospace';
  ctx.textAlign = 'center';
  ctx.textBaseline = 'middle';
  ctx.fillText(text, 64, 34);

  const tex = new THREE.CanvasTexture(canvas);
  tex.minFilter = THREE.LinearFilter;
  const sprite = new THREE.Sprite(new THREE.SpriteMaterial({ map: tex, transparent: true }));
  sprite.scale.set(0.9, 0.45, 1);
  return sprite;
}

const NetworkTopology3D: React.FC<NetworkTopology3DProps> = ({ nodeStatuses, messages }) => {
  const theme = useThemeStore((s) => s.theme);
  const mountRef = React.useRef<HTMLDivElement>(null);
  const sceneRef = React.useRef<THREE.Scene | null>(null);
  const groupRef = React.useRef<THREE.Group | null>(null);
  const positionsRef = React.useRef<Map<string, THREE.Vector3>>(new Map());
  const packetsRef = React.useRef<Packet[]>([]);
  const nodeMeshRef = React.useRef<Map<string, THREE.Mesh>>(new Map());

  // One-time scene/camera/renderer setup.
  React.useEffect(() => {
    const mount = mountRef.current;
    if (!mount) return;

    const scene = new THREE.Scene();
    sceneRef.current = scene;

    const group = new THREE.Group();
    scene.add(group);
    groupRef.current = group;

    const width = mount.clientWidth || 480;
    const height = mount.clientHeight || 420;
    const camera = new THREE.PerspectiveCamera(50, width / height, 0.1, 100);
    camera.position.set(0, 3.4, 7.4);
    camera.lookAt(0, 0, 0);

    const renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true });
    renderer.setSize(width, height);
    renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2));
    mount.appendChild(renderer.domElement);

    const onResize = () => {
      const w = mount.clientWidth || width;
      const h = mount.clientHeight || height;
      camera.aspect = w / h;
      camera.updateProjectionMatrix();
      renderer.setSize(w, h);
    };
    window.addEventListener('resize', onResize);

    // Reduced motion holds a static three-quarter view instead of spinning,
    // rather than dropping the visualisation entirely.
    const reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    group.rotation.y = reduceMotion ? 0.5 : 0;

    let frameId = 0;
    const animate = () => {
      if (!reduceMotion) group.rotation.y += 0.0016;

      // Advance packets along their edge and retire the finished ones.
      const now = performance.now();
      const live: Packet[] = [];
      for (const p of packetsRef.current) {
        const t = (now - p.born) / PACKET_MS;
        if (t >= 1) {
          group.remove(p.mesh);
          p.mesh.geometry.dispose();
          (p.mesh.material as THREE.Material).dispose();
          continue;
        }
        p.mesh.position.lerpVectors(p.from, p.to, t);
        // Arc slightly above the plane so overlapping edges stay legible.
        p.mesh.position.y += Math.sin(t * Math.PI) * 0.55;
        const s = 1 - Math.abs(t - 0.5) * 0.6;
        p.mesh.scale.setScalar(s);
        live.push(p);
      }
      packetsRef.current = live;

      renderer.render(scene, camera);
      frameId = requestAnimationFrame(animate);
    };
    animate();

    return () => {
      cancelAnimationFrame(frameId);
      window.removeEventListener('resize', onResize);
      renderer.dispose();
      mount.removeChild(renderer.domElement);
      sceneRef.current = null;
      groupRef.current = null;
      packetsRef.current = [];
      nodeMeshRef.current.clear();
    };
  }, []);

  // Rebuild the node/edge layout whenever the set of nodes or their roles change.
  const layoutKey = Object.entries(nodeStatuses)
    .map(([id, s]) => `${id}:${s.role}:${s.term}`)
    .sort()
    .join('|');

  React.useEffect(() => {
    const group = groupRef.current;
    if (!group) return;

    // Dispose before clearing: three.js does not free GPU buffers on remove.
    // Packets are excluded — they own their own lifecycle in the rAF loop.
    const packetMeshes = new Set(packetsRef.current.map((p) => p.mesh));
    for (const child of [...group.children]) {
      if (packetMeshes.has(child as THREE.Mesh)) continue;
      group.remove(child);
      const c = child as THREE.Mesh | THREE.LineSegments | THREE.Sprite;
      (c as THREE.Mesh).geometry?.dispose();
      const mat = (c as THREE.Mesh).material;
      if (Array.isArray(mat)) mat.forEach((m) => m.dispose());
      else mat?.dispose();
    }
    nodeMeshRef.current.clear();

    const ink = themedInk();
    const ids = Object.keys(nodeStatuses).sort();
    if (ids.length === 0) {
      positionsRef.current = new Map();
      return;
    }

    const radius = 2.5;
    const positions = new Map<string, THREE.Vector3>();

    ids.forEach((id, i) => {
      const angle = (i / ids.length) * Math.PI * 2;
      const pos = new THREE.Vector3(radius * Math.cos(angle), 0, radius * Math.sin(angle));
      positions.set(id, pos);

      const status = nodeStatuses[id];
      const color = roleColor[status.role] ?? roleColor.unknown;

      // The leader renders larger, so role reads from shape as well as hue
      // and survives a monochrome screenshot.
      const size = status.role === 'leader' ? 0.86 : 0.62;
      const geometry = new THREE.BoxGeometry(size, size, size);
      const mesh = new THREE.Mesh(geometry, new THREE.MeshBasicMaterial({ color }));
      mesh.position.copy(pos);
      mesh.rotation.y = angle;
      group.add(mesh);
      nodeMeshRef.current.set(id, mesh);

      const edges = new THREE.LineSegments(
        new THREE.EdgesGeometry(geometry),
        new THREE.LineBasicMaterial({ color: ink })
      );
      edges.position.copy(pos);
      edges.rotation.y = angle;
      group.add(edges);

      const label = makeLabel(id);
      label.position.copy(pos).add(new THREE.Vector3(0, size / 2 + 0.42, 0));
      group.add(label);
    });

    positionsRef.current = positions;

    const edgeMaterial = new THREE.LineBasicMaterial({ color: ink, transparent: true, opacity: 0.35 });
    for (let i = 0; i < ids.length; i++) {
      for (let j = i + 1; j < ids.length; j++) {
        const geometry = new THREE.BufferGeometry().setFromPoints([
          positions.get(ids[i])!,
          positions.get(ids[j])!
        ]);
        group.add(new THREE.Line(geometry, edgeMaterial));
      }
    }
    // `theme` participates so the scene is rebuilt with the new structural
    // colour when the operator flips the toggle.
  }, [layoutKey, nodeStatuses, theme]);

  // Spawn a packet per newly-arrived message.
  React.useEffect(() => {
    const group = groupRef.current;
    if (!group || !messages || messages.length === 0) return;
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;

    const positions = positionsRef.current;
    // Two caps. The per-batch one keeps any single tick from flooding the
    // scene; the concurrent one keeps a sustained high-traffic run from
    // accumulating into an unreadable cloud. Dropping packets here is
    // correct — this is an illustration of traffic, not an audit of it.
    const MAX_CONCURRENT = 44;
    const budget = Math.max(0, MAX_CONCURRENT - packetsRef.current.length);
    const take = messages.slice(0, Math.min(6, budget));
    const now = performance.now();

    take.forEach((m, i) => {
      const from = positions.get(m.from);
      const to = positions.get(m.to);
      if (!from || !to) return;

      const color = msgColor[m.kind] ?? 0x4a4a4a;
      const mesh = new THREE.Mesh(
        new THREE.SphereGeometry(0.11, 10, 10),
        new THREE.MeshBasicMaterial({ color })
      );
      mesh.position.copy(from);
      group.add(mesh);

      packetsRef.current.push({
        mesh,
        from: from.clone(),
        to: to.clone(),
        // Stagger within the batch so packets read as a stream rather than
        // one simultaneous flash.
        born: now + i * 70
      });
    });
  }, [messages]);

  const count = Object.keys(nodeStatuses).length;
  return (
    <div
      ref={mountRef}
      className="topology-3d-mount"
      role="img"
      aria-label={`Cluster topology, ${count} nodes, live message traffic`}
    />
  );
};

export default NetworkTopology3D;
