import { createContext, useContext, useEffect, useState } from 'react';
import { jwtDecode } from 'jwt-decode';

interface RoleContextType {
  roles: string[];
  loading: boolean;
  hasRole: (role: string) => boolean;
  hasAnyRole: (roles: string[]) => boolean;
}

const RoleContext = createContext<RoleContextType>({
  roles: [],
  loading: true,
  hasRole: () => false,
  hasAnyRole: () => false,
});

export const useRoles = () => useContext(RoleContext);

export const RoleProvider = ({ children }: { children: React.ReactNode }) => {
  const [roles, setRoles] = useState<string[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    const token = localStorage.getItem('token');
    if (token) {
      try {
        const decoded: any = jwtDecode(token);
        setRoles(decoded.roles || []);
      } catch (e) {
        console.error('Failed to decode token', e);
        setRoles([]);
      }
    }
    setLoading(false);
  }, []);

  const hasRole = (role: string) => roles.includes(role);
  const hasAnyRole = (requiredRoles: string[]) => requiredRoles.some(r => roles.includes(r));

  return (
    <RoleContext.Provider value={{ roles, loading, hasRole, hasAnyRole }}>
      {children}
    </RoleContext.Provider>
  );
};
