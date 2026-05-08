import { configureStore, createSlice, createAsyncThunk } from '@reduxjs/toolkit';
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

const graphql = async (query: string, variables?: any) => {
  const res = await api.post('/graphql', { query, variables });
  if (res.data.errors) throw new Error(res.data.errors[0].message);
  return res.data.data;
};

export const fetchModuleCount = createAsyncThunk(
  'module/fetchCount',
  async (query: string) => {
    const data = await graphql(query);
    const firstKey = Object.keys(data)[0];
    return { query, count: data[firstKey]?.length || 0 };
  }
);

const moduleSlice = createSlice({
  name: 'module',
  initialState: { counts: {} as Record<string, number>, loading: false },
  reducers: {},
  extraReducers: (builder) => {
    builder
      .addCase(fetchModuleCount.pending, (state) => { state.loading = true; })
      .addCase(fetchModuleCount.fulfilled, (state, action) => {
        state.counts[action.payload.query] = action.payload.count;
        state.loading = false;
      });
  },
});

export const store = configureStore({
  reducer: {
    module: moduleSlice.reducer,
  },
});

export type RootState = ReturnType<typeof store.getState>;
export type AppDispatch = typeof store.dispatch;
