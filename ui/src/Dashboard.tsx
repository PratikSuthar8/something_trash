import { useState, useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
import { motion } from 'framer-motion';
import { 
  LayoutDashboard, Users, DollarSign, ShoppingCart, Package, 
  Truck, FolderKanban, Warehouse, GraduationCap, 
  TrendingUp, Activity, Sparkles
} from 'lucide-react';
import { graphql } from './lib/api';
import { useRoles } from './context/RoleContext';

const modules = [
  { name: 'Core', icon: LayoutDashboard, query: '{ core_health { status } }', path: '/core', roles: ['admin'] },
  { name: 'HCM', icon: Users, query: '{ employee_list { id } }', path: '/hcm', roles: ['admin', 'hr_admin'] },
  { name: 'Finance', icon: DollarSign, query: '{ account_list { id } }', path: '/finance', roles: ['admin', 'finance'] },
  { name: 'CRM', icon: ShoppingCart, query: '{ customer_list { id } }', path: '/crm', roles: ['admin', 'sales'] },
  { name: 'Inventory', icon: Package, query: '{ product_list { id } }', path: '/inventory', roles: ['admin', 'inventory'] },
  { name: 'SCM', icon: Truck, query: '{ forecast_result_list { id } }', path: '/scm', roles: ['admin', 'procurement'] },
  { name: 'Project', icon: FolderKanban, query: '{ project_list { id } }', path: '/projects', roles: ['admin', 'project_manager'] },
  { name: 'Warehouse', icon: Warehouse, query: '{ purchase_order_list { id } }', path: '/warehouse', roles: ['admin', 'warehouse'] },
  { name: 'Talent', icon: GraduationCap, query: '{ applicant_list { id } }', path: '/talent', roles: ['admin', 'hr_admin'] },
];

function ModuleCard({ module, count, isVisible }: { module: typeof modules[0]; count: number | null; isVisible: boolean }) {
  const navigate = useNavigate();
  if (!isVisible) return null;
  return (
    <motion.div
      initial={{ opacity: 0, y: 20 }}
      animate={{ opacity: 1, y: 0 }}
      whileHover={{ scale: 1.05, y: -8 }}
      transition={{ duration: 0.3 }}
      className="bg-white rounded-xl shadow-lg p-6 cursor-pointer border border-gray-100"
      onClick={() => navigate(module.path)}
    >
      <module.icon className="w-12 h-12 text-indigo-600 mb-4" />
      <h2 className="text-2xl font-semibold">{module.name}</h2>
      <p className="text-sm text-gray-500 mt-1">
        {count === null ? 'Loading...' : `${count} records`}
      </p>
    </motion.div>
  );
}

export default function Dashboard() {
  const [counts, setCounts] = useState<Record<string, number | null>>({});
  const { roles, loading: rolesLoading } = useRoles();
  const navigate = useNavigate();

  useEffect(() => {
    modules.forEach(async (mod) => {
      try {
        const data = await graphql(mod.query);
        const firstKey = Object.keys(data)[0];
        setCounts(prev => ({ ...prev, [mod.query]: data[firstKey]?.length || 0 }));
      } catch (err) {
        setCounts(prev => ({ ...prev, [mod.query]: 0 }));
      }
    });
  }, []);

  if (rolesLoading) return <div className="min-h-screen bg-gray-50 p-8">Loading permissions...</div>;

  const visibleModules = modules.filter(mod => mod.roles.some(r => roles.includes(r)) || roles.includes('admin'));

  const totalRecords = Object.values(counts).reduce((a, b) => a + (b || 0), 0);

  return (
    <div className="min-h-screen bg-gray-50">
      <div className="bg-gradient-to-r from-indigo-900 via-purple-900 to-pink-900 p-8">
        <div className="flex items-center justify-between">
          <div>
            <h1 className="text-4xl md:text-6xl font-bold text-white tracking-tight">
              InnoWebix
            </h1>
            <p className="text-white/70 mt-2 text-lg">Business Intelligence Platform</p>
            <p className="text-white/50 text-sm mt-1">Logged in as: {roles.join(', ') || 'user'}</p>
          </div>
          <div className="bg-white/10 backdrop-blur rounded-2xl px-6 py-3">
            <div className="flex items-center gap-3">
              <Activity className="text-white/80" />
              <div>
                <p className="text-white/60 text-xs">TOTAL RECORDS</p>
                <p className="text-white text-2xl font-bold">{totalRecords}</p>
              </div>
              <TrendingUp className="text-green-400" />
            </div>
          </div>
        </div>
      </div>
      <div className="px-8 py-12">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-6 max-w-7xl mx-auto">
          {visibleModules.map(mod => (
            <ModuleCard key={mod.name} module={mod} count={counts[mod.query] ?? null} isVisible={true} />
          ))}
        </div>
      </div>
    </div>
  );
}
