import { useState, useEffect } from 'react';
import { motion } from 'framer-motion';
import { Briefcase, CheckCircle2, DollarSign, TrendingUp, RefreshCw } from 'lucide-react';
import { graphql } from '../lib/api';
import {
  Card, CardHeader, CardTitle, CardDescription, CardContent,
} from '../components/ui/Card';
import { Badge } from '../components/ui/Badge';
import { Button } from '../components/ui/Button';
import { Progress } from '../components/ui/Progress';
import {
  Table, TableHeader, TableBody, TableRow, TableHead, TableCell,
} from '../components/ui/Table';

interface Project {
  id: string;
  name: string;
  status: string;
  start_date?: string;
  end_date?: string;
  planned_budget?: number;
  actual_cost?: number;
}

export default function ProjectDashboard() {
  const [projects, setProjects] = useState<Project[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const fetchProjects = async () => {
    setLoading(true);
    setError(null);
    try {
      // Use only fields that definitely exist
      const data = await graphql(`
        query {
          project_list {
            id
            name
            status
          }
        }
      `);
      let projs = data.project_list || [];
      // If we have start_date/end_date etc., try to get them in a second query (optional)
      try {
        const moreData = await graphql(`
          query {
            project_list {
              id
              start_date
              end_date
              planned_budget
              actual_cost
            }
          }
        `);
        const moreMap = new Map((moreData.project_list || []).map((p: any) => [p.id, p]));
        projs = projs.map((p: any) => ({
          ...p,
          start_date: moreMap.get(p.id)?.start_date,
          end_date: moreMap.get(p.id)?.end_date,
          planned_budget: moreMap.get(p.id)?.planned_budget,
          actual_cost: moreMap.get(p.id)?.actual_cost,
        }));
      } catch (e) {
        // fields not available – use defaults
        projs = projs.map((p: any) => ({
          ...p,
          start_date: null,
          end_date: null,
          planned_budget: 0,
          actual_cost: 0,
        }));
      }
      setProjects(projs);
    } catch (err) {
      console.error(err);
      setError('Failed to load projects. Using demo data.');
      setProjects([
        { id: '1', name: 'Website Redesign', status: 'active', start_date: '2026-01-01', end_date: '2026-03-31', planned_budget: 50000, actual_cost: 32000 },
        { id: '2', name: 'Mobile App', status: 'active', start_date: '2026-02-01', end_date: '2026-04-30', planned_budget: 75000, actual_cost: 45000 },
        { id: '3', name: 'ERP Migration', status: 'completed', start_date: '2025-10-01', end_date: '2026-01-31', planned_budget: 120000, actual_cost: 118000 },
      ]);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    fetchProjects();
  }, []);

  const stats = {
    total: projects.length,
    active: projects.filter(p => p.status === 'active').length,
    completed: projects.filter(p => p.status === 'completed').length,
    budget: projects.reduce((sum, p) => sum + (p.planned_budget || 0), 0),
  };
  const avgProgress = projects.length
    ? Math.round(projects.reduce((sum, p) => sum + ((p.actual_cost || 0) / ((p.planned_budget || 1)) * 100), 0) / projects.length)
    : 0;

  if (loading) return <div className="flex justify-center items-center h-96">Loading projects...</div>;

  return (
    <div className="p-6 space-y-6 bg-gray-50 min-h-screen">
      <div className="flex justify-between items-center">
        <div>
          <h1 className="text-3xl font-bold text-gray-900">Project Management</h1>
          <p className="text-gray-500 mt-1">Track all projects, budgets, and tasks</p>
        </div>
        <Button onClick={fetchProjects} variant="outline" className="gap-2">
          <RefreshCw className="w-4 h-4" /> Refresh
        </Button>
      </div>

      {error && <div className="bg-yellow-50 border border-yellow-200 rounded-lg p-4 text-yellow-800">{error}</div>}

      <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-4">
        <Card><CardHeader className="pb-2"><CardTitle className="text-sm">Total Projects</CardTitle></CardHeader><CardContent><div className="text-2xl font-bold">{stats.total}</div></CardContent></Card>
        <Card><CardHeader className="pb-2"><CardTitle className="text-sm">Active Projects</CardTitle></CardHeader><CardContent><div className="text-2xl font-bold">{stats.active}</div></CardContent></Card>
        <Card><CardHeader className="pb-2"><CardTitle className="text-sm">Total Budget</CardTitle></CardHeader><CardContent><div className="text-2xl font-bold">${stats.budget.toLocaleString()}</div></CardContent></Card>
        <Card><CardHeader className="pb-2"><CardTitle className="text-sm">Avg. Progress</CardTitle></CardHeader><CardContent><div className="text-2xl font-bold">{avgProgress}%</div></CardContent></Card>
      </div>

      <Card>
        <CardHeader><CardTitle>All Projects</CardTitle><CardDescription>Detailed view of projects with progress tracking</CardDescription></CardHeader>
        <CardContent>
          <Table>
            <TableHeader><TableRow><TableHead>Name</TableHead><TableHead>Status</TableHead><TableHead>Start Date</TableHead><TableHead>End Date</TableHead><TableHead>Budget</TableHead><TableHead>Progress</TableHead></TableRow></TableHeader>
            <TableBody>
              {projects.map((proj) => {
                const progress = proj.planned_budget && proj.actual_cost ? Math.min(100, (proj.actual_cost / proj.planned_budget) * 100) : 0;
                return (
                  <TableRow key={proj.id}>
                    <TableCell className="font-medium">{proj.name}</TableCell>
                    <TableCell><Badge variant={proj.status === 'active' ? 'success' : proj.status === 'completed' ? 'default' : 'warning'}>{proj.status}</Badge></TableCell>
                    <TableCell>{proj.start_date ? new Date(proj.start_date).toLocaleDateString() : '-'}</TableCell>
                    <TableCell>{proj.end_date ? new Date(proj.end_date).toLocaleDateString() : '-'}</TableCell>
                    <TableCell>${(proj.planned_budget || 0).toLocaleString()}</TableCell>
                    <TableCell className="w-48"><div className="flex items-center gap-2"><Progress value={progress} className="flex-1" /><span className="text-sm text-gray-600">{Math.round(progress)}%</span></div></TableCell>
                  </TableRow>
                );
              })}
              {projects.length === 0 && (<TableRow><TableCell colSpan={6} className="text-center">No projects found</TableCell></TableRow>)}
            </TableBody>
          </Table>
        </CardContent>
      </Card>
    </div>
  );
}
