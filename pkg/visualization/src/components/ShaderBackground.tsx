import React from 'react';

// Ported from the Stitch export's ANIMATION_22 shader (shader/code.html):
// a Bauhaus-palette technical grid with a scanning bar and a cursor-tracked
// distortion. Kept as raw WebGL — pulling in a shader library for one
// fullscreen quad would cost more than the quad.

const VERT = `attribute vec2 a_position;
varying vec2 v_texCoord;
void main() {
  v_texCoord = a_position * 0.5 + 0.5;
  gl_Position = vec4(a_position, 0.0, 1.0);
}`;

const FRAG = `precision highp float;
uniform float u_time;
uniform vec2 u_resolution;
uniform vec2 u_mouse;
varying vec2 v_texCoord;

void main() {
    vec2 uv = v_texCoord;
    vec2 mouse = u_mouse / u_resolution;

    // Bauhaus palette
    vec3 bg    = vec3(0.06, 0.06, 0.06);
    vec3 red   = vec3(0.85, 0.10, 0.10);
    vec3 blue  = vec3(0.10, 0.30, 0.70);

    // Technical grid, aspect-corrected so cells stay square on wide viewports
    float aspect = u_resolution.x / max(u_resolution.y, 1.0);
    vec2 gridUv = uv * vec2(30.0 * aspect, 30.0);
    vec2 f = fract(gridUv);

    float line = step(0.98, f.x) + step(0.98, f.y);
    vec3 col = mix(bg, vec3(0.15), line);

    // Cursor "data distortion"
    float d = distance(uv * vec2(aspect, 1.0), mouse * vec2(aspect, 1.0));
    col = mix(col, blue, smoothstep(0.25, 0.0, d) * 0.35);

    // Scanning bar
    float scan = smoothstep(0.95, 1.0, sin(uv.y * 10.0 - u_time * 1.5));
    col += red * scan * 0.12;

    gl_FragColor = vec4(col, 1.0);
}`;

function compile(gl: WebGLRenderingContext, type: number, src: string): WebGLShader | null {
  const sh = gl.createShader(type);
  if (!sh) return null;
  gl.shaderSource(sh, src);
  gl.compileShader(sh);
  if (!gl.getShaderParameter(sh, gl.COMPILE_STATUS)) {
    console.error('shader compile failed:', gl.getShaderInfoLog(sh));
    gl.deleteShader(sh);
    return null;
  }
  return sh;
}

const ShaderBackground: React.FC<{ className?: string }> = ({ className }) => {
  const ref = React.useRef<HTMLCanvasElement>(null);

  React.useEffect(() => {
    const canvas = ref.current;
    if (!canvas) return;

    const gl = (canvas.getContext('webgl') ||
      canvas.getContext('experimental-webgl')) as WebGLRenderingContext | null;
    // No WebGL (headless, blocklisted driver, --disable-gpu): the section
    // behind this canvas is a solid ink block, so losing the shader costs
    // decoration, never legibility.
    if (!gl) return;

    const vs = compile(gl, gl.VERTEX_SHADER, VERT);
    const fs = compile(gl, gl.FRAGMENT_SHADER, FRAG);
    if (!vs || !fs) return;

    const prog = gl.createProgram();
    if (!prog) return;
    gl.attachShader(prog, vs);
    gl.attachShader(prog, fs);
    gl.linkProgram(prog);
    if (!gl.getProgramParameter(prog, gl.LINK_STATUS)) {
      console.error('shader link failed:', gl.getProgramInfoLog(prog));
      return;
    }
    gl.useProgram(prog);

    const buf = gl.createBuffer();
    gl.bindBuffer(gl.ARRAY_BUFFER, buf);
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 1, -1, -1, 1, 1, 1]), gl.STATIC_DRAW);
    const pos = gl.getAttribLocation(prog, 'a_position');
    gl.enableVertexAttribArray(pos);
    gl.vertexAttribPointer(pos, 2, gl.FLOAT, false, 0, 0);

    const uTime = gl.getUniformLocation(prog, 'u_time');
    const uRes = gl.getUniformLocation(prog, 'u_resolution');
    const uMouse = gl.getUniformLocation(prog, 'u_mouse');

    // Cap the drawing buffer at 1x rather than devicePixelRatio: this is a
    // low-frequency background, and a 2x buffer doubles fragment cost for
    // detail nobody can see.
    const syncSize = () => {
      const w = Math.max(1, canvas.clientWidth);
      const h = Math.max(1, canvas.clientHeight);
      if (canvas.width !== w || canvas.height !== h) {
        canvas.width = w;
        canvas.height = h;
      }
    };
    syncSize();

    const ro = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(syncSize) : null;
    ro?.observe(canvas);

    const mouse = { x: canvas.width / 2, y: canvas.height / 2 };
    const onMove = (e: MouseEvent) => {
      const r = canvas.getBoundingClientRect();
      if (!r.width || !r.height) return;
      mouse.x = ((e.clientX - r.left) / r.width) * canvas.width;
      mouse.y = (1 - (e.clientY - r.top) / r.height) * canvas.height;
    };
    window.addEventListener('mousemove', onMove);

    const reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;

    let frame = 0;
    let running = true;
    const draw = (t: number) => {
      if (!running) return;
      if (!ro) syncSize();
      gl.viewport(0, 0, canvas.width, canvas.height);
      // Reduced motion: render one static frame's worth of time forever, so
      // the grid and cursor distortion still exist but nothing animates.
      gl.uniform1f(uTime, reduceMotion ? 0 : t * 0.001);
      gl.uniform2f(uRes, canvas.width, canvas.height);
      gl.uniform2f(uMouse, mouse.x, mouse.y);
      gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
      frame = requestAnimationFrame(draw);
    };
    frame = requestAnimationFrame(draw);

    // Stop rendering while the tab is hidden — a background rAF loop on a
    // fullscreen fragment shader is a real battery cost.
    const onVisibility = () => {
      if (document.hidden) {
        running = false;
        cancelAnimationFrame(frame);
      } else if (!running) {
        running = true;
        frame = requestAnimationFrame(draw);
      }
    };
    document.addEventListener('visibilitychange', onVisibility);

    return () => {
      running = false;
      cancelAnimationFrame(frame);
      document.removeEventListener('visibilitychange', onVisibility);
      window.removeEventListener('mousemove', onMove);
      ro?.disconnect();
      gl.deleteBuffer(buf);
      gl.deleteProgram(prog);
      gl.deleteShader(vs);
      gl.deleteShader(fs);
    };
  }, []);

  return <canvas ref={ref} className={className} aria-hidden="true" />;
};

export default ShaderBackground;
