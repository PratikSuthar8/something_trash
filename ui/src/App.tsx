import { BrowserRouter, Routes, Route, Navigate } from 'react-router-dom';
import { RoleProvider } from './context/RoleContext';
import Login from './pages/Login';
import Dashboard from './Dashboard';
import HCMDashboard from './pages/HCMDashboard';
import FinanceDashboard from './pages/FinanceDashboard';
import CRMDashboard from './pages/CRMDashboard';
import InventoryDashboard from './pages/InventoryDashboard';
import SCMDashboard from './pages/SCMDashboard';
import WarehouseDashboard from './pages/WarehouseDashboard';
import TalentDashboard from './pages/TalentDashboard';
import ProjectDashboard from './pages/ProjectDashboard';

function PrivateRoute({ children }: { children: JSX.Element }) {
  const token = localStorage.getItem('token');
  return token ? children : <Navigate to="/login" />;
}

export default function App() {
  return (
    <RoleProvider>
      <BrowserRouter>
        <Routes>
          <Route path="/login" element={<Login />} />
          <Route path="/" element={<PrivateRoute><Dashboard /></PrivateRoute>} />
          <Route path="/hcm" element={<PrivateRoute><HCMDashboard /></PrivateRoute>} />
          <Route path="/finance" element={<PrivateRoute><FinanceDashboard /></PrivateRoute>} />
          <Route path="/crm" element={<PrivateRoute><CRMDashboard /></PrivateRoute>} />
          <Route path="/inventory" element={<PrivateRoute><InventoryDashboard /></PrivateRoute>} />
          <Route path="/scm" element={<PrivateRoute><SCMDashboard /></PrivateRoute>} />
          <Route path="/warehouse" element={<PrivateRoute><WarehouseDashboard /></PrivateRoute>} />
          <Route path="/talent" element={<PrivateRoute><TalentDashboard /></PrivateRoute>} />
          <Route path="/projects" element={<PrivateRoute><ProjectDashboard /></PrivateRoute>} />
        </Routes>
      </BrowserRouter>
    </RoleProvider>
  );
}
