import React from 'react';
import * as THREE from 'three';
import type { NodeStatus } from '../types/run';

interface NetworkTopology3DProps {
  nodeStatuses: Record<string, NodeStatus>;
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
const INK = 0x1a1a1a;

const NetworkTopology3D: React.FC<NetworkTopology3DProps> = ({ nodeStatuses }) => {
  const mountRef = React.useRef<HTMLDivElement>(null);
  const sceneRef = React.useRef<THREE.Scene | null>(null);
  const groupRef = React.useRef<THREE.Group | null>(null);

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
    camera.position.set(0, 2.6, 7.2);
    camera.lookAt(0, 0, 0);

    // alpha: true keeps the dotted paper grid behind the canvas visible.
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

    // Respect reduced-motion: hold a static three-quarter view instead of
    // spinning, rather than dropping the visualisation entirely.
    const reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    group.rotation.y = reduceMotion ? 0.5 : 0;

    let frameId: number;
    const animate = () => {
      if (!reduceMotion) group.rotation.y += 0.0022;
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
    };
  }, []);

  // Rebuild the node/edge layout whenever the set of known nodes changes.
  React.useEffect(() => {
    const group = groupRef.current;
    if (!group) return;

    // Dispose before clearing: three.js does not free GPU buffers on remove,
    // and this effect re-runs on every batch of node updates.
    for (const child of [...group.children]) {
      group.remove(child);
      const withGeom = child as THREE.Mesh | THREE.LineSegments;
      withGeom.geometry?.dispose();
      const mat = withGeom.material;
      if (Array.isArray(mat)) mat.forEach((m) => m.dispose());
      else mat?.dispose();
    }

    const ids = Object.keys(nodeStatuses).sort();
    if (ids.length === 0) return;

    const radius = 2.5;
    const positions = new Map<string, THREE.Vector3>();

    ids.forEach((id, i) => {
      const angle = (i / ids.length) * Math.PI * 2;
      const pos = new THREE.Vector3(radius * Math.cos(angle), 0, radius * Math.sin(angle));
      positions.set(id, pos);

      const status = nodeStatuses[id];
      const color = roleColor[status.role] ?? roleColor.unknown;

      // The leader gets a visibly larger block — role is legible from shape
      // as well as colour, so it survives a monochrome screenshot.
      const size = status.role === 'leader' ? 0.86 : 0.62;
      const geometry = new THREE.BoxGeometry(size, size, size);
      const mesh = new THREE.Mesh(geometry, new THREE.MeshBasicMaterial({ color }));
      mesh.position.copy(pos);
      mesh.rotation.y = angle;
      group.add(mesh);

      const edges = new THREE.LineSegments(
        new THREE.EdgesGeometry(geometry),
        new THREE.LineBasicMaterial({ color: INK })
      );
      edges.position.copy(pos);
      edges.rotation.y = angle;
      group.add(edges);
    });

    const edgeMaterial = new THREE.LineBasicMaterial({ color: INK, transparent: true, opacity: 0.35 });
    for (let i = 0; i < ids.length; i++) {
      for (let j = i + 1; j < ids.length; j++) {
        const geometry = new THREE.BufferGeometry().setFromPoints([
          positions.get(ids[i])!,
          positions.get(ids[j])!
        ]);
        group.add(new THREE.Line(geometry, edgeMaterial));
      }
    }
  }, [nodeStatuses]);

  return (
    <div
      ref={mountRef}
      className="topology-3d-mount"
      role="img"
      aria-label={`Cluster topology, ${Object.keys(nodeStatuses).length} nodes`}
    />
  );
};

export default NetworkTopology3D;
