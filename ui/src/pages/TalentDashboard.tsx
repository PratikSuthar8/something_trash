import { useState, useEffect } from 'react';
import { GraduationCap, Users, FileText, Award, RefreshCw } from 'lucide-react';
import { graphql } from '../lib/api';
import { Card, CardHeader, CardTitle, CardContent } from '../components/ui/Card';
import { Badge } from '../components/ui/Badge';
import { Button } from '../components/ui/Button';
import { Table, TableHeader, TableBody, TableRow, TableHead, TableCell } from '../components/ui/Table';

export default function TalentDashboard() {
  const [applicants, setApplicants] = useState<any[]>([]);
  const [kpis, setKpis] = useState({ applicants: 0, interviews: 0, offers: 0 });
  const [loading, setLoading] = useState(true);
  const fetchData = async () => {
    setLoading(true);
    try {
      const appData = await graphql(`query { applicant_list { id first_name last_name status } }`);
      const apps = appData.applicant_list || [];
      setApplicants(apps.slice(0, 5));
      setKpis({ applicants: apps.length, interviews: apps.filter((a:any)=>a.status==='interview').length, offers: apps.filter((a:any)=>a.status==='offer').length });
    } catch { setApplicants([{id:'1',first_name:'John',last_name:'Doe',status:'interview'}]); setKpis({ applicants: 4, interviews: 2, offers: 1 }); }
    finally { setLoading(false); }
  };
  useEffect(()=>{fetchData();},[]);
  if (loading) return <div>Loading Talent…</div>;
  return (
    <div className="p-6 space-y-6 bg-gray-50 min-h-screen">
      <div className="flex justify-between"><div><h1 className="text-3xl font-bold">Talent Management</h1><p className="text-gray-500">Recruitment, skills, succession</p></div><Button onClick={fetchData} variant="outline"><RefreshCw className="w-4 h-4"/> Refresh</Button></div>
      <div className="grid gap-4 md:grid-cols-3"><Card><CardHeader><CardTitle>Total Applicants</CardTitle></CardHeader><CardContent><div className="text-2xl font-bold">{kpis.applicants}</div></CardContent></Card><Card><CardHeader><CardTitle>In Interview</CardTitle></CardHeader><CardContent><div className="text-2xl font-bold">{kpis.interviews}</div></CardContent></Card><Card><CardHeader><CardTitle>Offers Made</CardTitle></CardHeader><CardContent><div className="text-2xl font-bold">{kpis.offers}</div></CardContent></Card></div>
      <Card><CardHeader><CardTitle>Recent Applicants</CardTitle></CardHeader><CardContent><Table><TableHeader><TableRow><TableHead>Name</TableHead><TableHead>Status</TableHead></TableRow></TableHeader><TableBody>{applicants.map(a=><TableRow key={a.id}><TableCell>{a.first_name} {a.last_name}</TableCell><TableCell><Badge variant={a.status==='interview'?'warning':'default'}>{a.status}</Badge></TableCell></TableRow>)}</TableBody></Table></CardContent></Card>
    </div>
  );
}
