import { BrowserRouter, Routes, Route } from 'react-router-dom';
import TopBar from './components/TopBar';
import SideNav from './components/SideNav';
import Monitor from './pages/Monitor';
import Runner from './pages/Runner';
import History from './pages/History';
import Logs from './pages/Logs';

function App() {
  return (
    <BrowserRouter>
      <div className="shell">
        <TopBar />
        <SideNav />
        <main className="shell-main">
          <Routes>
            <Route path="/" element={<Monitor />} />
            <Route path="/runner" element={<Runner />} />
            <Route path="/history" element={<History />} />
            <Route path="/logs" element={<Logs />} />
            <Route path="/logs/:runId" element={<Logs />} />
          </Routes>
        </main>
      </div>
    </BrowserRouter>
  );
}

export default App;
