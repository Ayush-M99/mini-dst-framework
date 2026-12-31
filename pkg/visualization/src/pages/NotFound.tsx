import React from 'react';
import { Link, useLocation } from 'react-router-dom';

const NotFound: React.FC = () => {
  const { pathname } = useLocation();
  return (
    <div className="empty-state">
      <h2>Page not found</h2>
      <p>There is nothing at <code>{pathname}</code>.</p>
      <Link className="btn btn-yellow" to="/runner">Open Runner</Link>
    </div>
  );
};

export default NotFound;
