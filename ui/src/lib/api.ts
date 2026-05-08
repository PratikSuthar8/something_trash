import axios from 'axios';

const api = axios.create({
  baseURL: 'http://localhost:8080',
  headers: { 'Content-Type': 'application/json' },
});

api.interceptors.request.use((config) => {
  const token = localStorage.getItem('token');
  if (token) config.headers.Authorization = `Bearer ${token}`;
  return config;
});

export const graphql = async (query: string, variables?: any) => {
  const res = await api.post('/graphql', { query, variables });
  if (res.data.errors) throw new Error(res.data.errors[0].message);
  return res.data.data;
};

export default api;
