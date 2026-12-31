import React from 'react';
import { BrowserRouter, Routes, Route, Outlet } from 'react-router-dom';
import { useLiveRunStore } from './store/liveRunStore';
import TopBar from './components/TopBar';
import SideNav from './components/SideNav';
import Landing from './pages/Landing';
import Monitor from './pages/Monitor';
import Runner from './pages/Runner';
import History from './pages/History';
import Logs from './pages/Logs';
import NotFound from './pages/NotFound';

// The landing page is the front door and deliberately sits outside the
// operator shell: it carries its own nav and runs full-bleed. Everything
// under ConsoleShell is the tool proper.
function ConsoleShell() {
  const reattach = useLiveRunStore((s) => s.reattach);

  // Entering the console is the moment to recover a run that the server is
  // still executing — after a reload, a deep link, or a fresh tab.
  React.useEffect(() => {
    void reattach();
  }, [reattach]);

  return (
    <div className="shell">
      <TopBar />
      <SideNav />
      <main className="shell-main">
        <Outlet />
      </main>
    </div>
  );
}

function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/" element={<Landing />} />
        <Route element={<ConsoleShell />}>
          <Route path="/monitor" element={<Monitor />} />
          <Route path="/runner" element={<Runner />} />
          <Route path="/history" element={<History />} />
          <Route path="/logs" element={<Logs />} />
          <Route path="/logs/:runId" element={<Logs />} />
          <Route path="*" element={<NotFound />} />
        </Route>
      </Routes>
    </BrowserRouter>
  );
}

export default App;
