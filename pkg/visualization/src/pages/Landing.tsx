import React from 'react';
import { Link } from 'react-router-dom';
import ShaderBackground from '../components/ShaderBackground';
import RaftDiagram from '../components/RaftDiagram';
import {
  CustomCursor,
  SplitText,
  useScrollReveal,
  useMagnetic
} from '../components/LandingMotion';
import { useThemeStore } from '../store/themeStore';
import { useRunsStore } from '../store/runsStore';
import {
  AlertIcon,
  SettingsIcon,
  ClockIcon,
  TerminalIcon,
  SunIcon,
  MoonIcon,
  ArrowRightIcon
} from '../components/Icons';

// The export's immersive landing page. Copy is taken verbatim from
// mini_dst_immersive_landing_page/code.html; the numbers in the stat strip
// are read from the real backend rather than invented, so the front door
// can't drift from what the tool actually did.

const pillars = [
  {
    icon: AlertIcon,
    title: 'Eradicate Flakiness',
    body: 'Tests run the same way, every single time. No more "it works on my machine".'
  },
  {
    icon: SettingsIcon,
    title: 'Total Control',
    body: 'We mock time, network, and disk. You control the environment down to the tick.'
  },
  {
    icon: ClockIcon,
    title: 'Time Travel',
    body: 'Capture the exact seed of a failure. Replay it. Fix it. Prove it.'
  }
];

const Landing: React.FC = () => {
  const { theme, toggle } = useThemeStore();
  const { runs, refresh } = useRunsStore();

  React.useEffect(() => {
    refresh();
  }, [refresh]);

  // Motion is attached after the DOM exists; both hooks no-op under
  // prefers-reduced-motion or a coarse pointer.
  useScrollReveal();
  useMagnetic();

  const totalEvents = runs.reduce((n, r) => n + r.eventCount, 0);
  const totalViolations = runs.reduce((n, r) => n + r.violationCount, 0);

  return (
    <div className="landing">
      <CustomCursor />
      <header className="landing-nav">
        <Link to="/" className="landing-wordmark magnetic">MINI-DST</Link>
        <nav className="landing-nav-links" aria-label="Landing sections">
          <a href="#concept">Concept</a>
          <a href="#system">System</a>
          <Link to="/logs">Logs</Link>
        </nav>
        <div className="landing-nav-actions">
          <button
            type="button"
            className="icon-btn btn-icon"
            onClick={toggle}
            title={theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'}
            aria-label={theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'}
            aria-pressed={theme === 'dark'}
          >
            {theme === 'dark' ? <SunIcon size={18} /> : <MoonIcon size={18} />}
          </button>
          <Link to="/runner" className="btn btn-yellow magnetic">Start Sim</Link>
        </div>
      </header>

      <main>
        <section className="landing-hero">
          {/* Decorative Bauhaus primitives — the export's floating blocks. */}
          <span className="landing-shape shape-a" data-reveal aria-hidden="true" />
          <span className="landing-shape shape-b" data-reveal aria-hidden="true" />
          <span className="landing-shape shape-c" data-reveal aria-hidden="true" />

          <div className="landing-hero-inner">
            <h1 className="landing-hero-title" data-reveal>
              <SplitText text="Hi, welcome to" />
              <span className="landing-hero-mark magnetic">Mini-DST</span>
            </h1>
            <p className="landing-hero-lede" data-reveal>
              Form follows function. Embrace determinism.
            </p>
            <div className="landing-hero-actions" data-reveal>
              <Link to="/runner" className="btn btn-blue btn-lg magnetic">
                Execute <ArrowRightIcon size={14} />
              </Link>
              <Link to="/monitor" className="btn btn-lg magnetic">Open Console</Link>
            </div>
          </div>

          <div className="landing-scroll" aria-hidden="true">
            <span>Scroll to execute</span>
            <span className="landing-scroll-rule" />
          </div>
        </section>

        <section className="landing-section landing-concept" id="concept">
          <div className="landing-two-col">
            <div>
              <h2 className="landing-h2" data-reveal>What is<br />Mini-DST?</h2>
              <p className="landing-body-lg" data-reveal>
                Deterministic Simulation Testing is not a luxury; it is a necessity
                for complex distributed systems.
              </p>
              <p className="landing-body" data-reveal>
                By controlling time, randomness, and concurrency, we isolate failure
                modes that traditional testing ignores. Every execution is
                reproducible. Every bug is traceable.
              </p>
            </div>

            {/* The export used a stock architectural photo here. A running
                illustration of the actual algorithm does the section's job
                better: it shows election, replication, a dropped packet and
                recovery in ten steps. */}
            <div className="landing-plate" data-reveal-right>
              <div className="landing-plate-offset" aria-hidden="true" />
              <div className="landing-plate-face">
                <RaftDiagram />
              </div>
            </div>
          </div>
        </section>

        <section className="landing-section landing-why" id="system">
          <h2 className="landing-h2 landing-h2-right" data-reveal>
            Why<br />Determinism?
          </h2>
          <div className="landing-figures" data-reveal>
            <div className="landing-figure">
              <span className="landing-figure-v">{runs.length}</span>
              <span className="landing-figure-k">Runs on disk</span>
            </div>
            <div className="landing-figure">
              <span className="landing-figure-v">{totalEvents.toLocaleString()}</span>
              <span className="landing-figure-k">Events simulated</span>
            </div>
            <div className="landing-figure">
              <span className={`landing-figure-v${totalViolations > 0 ? ' bad' : ''}`}>
                {totalViolations.toLocaleString()}
              </span>
              <span className="landing-figure-k">Violations caught</span>
            </div>
          </div>

          <div className="landing-pillars">
            {pillars.map(({ icon: Icon, title, body }) => (
              <article className="landing-pillar magnetic" key={title} data-reveal>
                <Icon size={34} />
                <h3>{title}</h3>
                <p>{body}</p>
              </article>
            ))}
          </div>
        </section>

        <section className="landing-cta">
          <ShaderBackground className="landing-cta-shader" />
          <span className="landing-cta-block block-red" data-reveal aria-hidden="true" />
          <span className="landing-cta-block block-blue" data-reveal aria-hidden="true" />
          <div className="landing-cta-inner">
            <p className="landing-cta-eyebrow" data-reveal>Initialize sequence</p>
            <h2 className="landing-cta-title" data-reveal>START<br />SIMULATION</h2>
            <Link to="/runner" className="landing-cta-btn magnetic" data-reveal>
              Execute <TerminalIcon size={26} />
            </Link>
          </div>
        </section>
      </main>

      <footer className="landing-footer">
        <span className="landing-footer-mark">MINI-DST</span>
        <nav className="landing-footer-links" aria-label="Footer">
          <Link to="/monitor">Console</Link>
          <Link to="/history">History</Link>
          <a href="https://raft.github.io/" target="_blank" rel="noreferrer">Raft</a>
        </nav>
        <span className="landing-footer-fine">
          Deterministic simulation testing. Form follows function.
        </span>
      </footer>
    </div>
  );
};

export default Landing;
