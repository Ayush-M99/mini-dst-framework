import React from 'react';
import * as THREE from 'three';
import type { NodeStatus } from '../types/run';

interface NetworkTopology3DProps {
  nodeStatuses: Record<string, NodeStatus>;
}

const roleColor: Record<string, number> = {
  follower: 0x60a5fa,
  candidate: 0xf59e0b,
  leader: 0x10b981,
  unknown: 0x64748b
};

const NetworkTopology3D: React.FC<NetworkTopology3DProps> = ({ nodeStatuses }) => {
  const mountRef = React.useRef<HTMLDivElement>(null);
  const sceneRef = React.useRef<THREE.Scene | null>(null);
  const nodeMeshesRef = React.useRef<Map<string, THREE.Mesh>>(new Map());

  // One-time scene/camera/renderer setup.
  React.useEffect(() => {
    const mount = mountRef.current;
    if (!mount) return;

    const scene = new THREE.Scene();
    sceneRef.current = scene;

    const width = mount.clientWidth || 480;
    const height = 280;
    const camera = new THREE.PerspectiveCamera(50, width / height, 0.1, 100);
    camera.position.set(0, 2.2, 7);
    camera.lookAt(0, 0, 0);

    const renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true });
    renderer.setSize(width, height);
    renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2));
    mount.appendChild(renderer.domElement);

    const ambient = new THREE.AmbientLight(0xffffff, 0.6);
    const point = new THREE.PointLight(0xffffff, 0.8);
    point.position.set(3, 4, 5);
    scene.add(ambient, point);

    let frameId: number;
    const animate = () => {
      scene.rotation.y += 0.0025;
      renderer.render(scene, camera);
      frameId = requestAnimationFrame(animate);
    };
    animate();

    return () => {
      cancelAnimationFrame(frameId);
      renderer.dispose();
      mount.removeChild(renderer.domElement);
      sceneRef.current = null;
      nodeMeshesRef.current.clear();
    };
  }, []);

  // Rebuild the node/edge layout whenever the set of known nodes changes.
  React.useEffect(() => {
    const scene = sceneRef.current;
    if (!scene) return;

    for (const mesh of nodeMeshesRef.current.values()) {
      scene.remove(mesh);
    }
    nodeMeshesRef.current.clear();
    for (let i = scene.children.length - 1; i >= 0; i--) {
      const child = scene.children[i];
      if (child instanceof THREE.Line) scene.remove(child);
    }

    const ids = Object.keys(nodeStatuses).sort();
    if (ids.length === 0) return;

    const radius = 2.4;
    const positions = new Map<string, THREE.Vector3>();
    ids.forEach((id, i) => {
      const angle = (i / ids.length) * Math.PI * 2;
      const pos = new THREE.Vector3(radius * Math.cos(angle), 0, radius * Math.sin(angle));
      positions.set(id, pos);

      const status = nodeStatuses[id];
      const color = roleColor[status.role] ?? roleColor.unknown;
      const geometry = new THREE.SphereGeometry(0.22, 24, 24);
      const material = new THREE.MeshStandardMaterial({ color, roughness: 0.4 });
      const mesh = new THREE.Mesh(geometry, material);
      mesh.position.copy(pos);
      scene.add(mesh);
      nodeMeshesRef.current.set(id, mesh);
    });

    const edgeMaterial = new THREE.LineBasicMaterial({ color: 0x334155, transparent: true, opacity: 0.4 });
    for (let i = 0; i < ids.length; i++) {
      for (let j = i + 1; j < ids.length; j++) {
        const geometry = new THREE.BufferGeometry().setFromPoints([
          positions.get(ids[i])!,
          positions.get(ids[j])!
        ]);
        scene.add(new THREE.Line(geometry, edgeMaterial));
      }
    }
  }, [nodeStatuses]);

  return <div ref={mountRef} className="topology-3d-mount" />;
};

export default NetworkTopology3D;
