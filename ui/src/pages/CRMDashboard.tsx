import { useState, useEffect } from 'react';
import { Users, ShoppingBag, DollarSign, TrendingUp, RefreshCw } from 'lucide-react';
import { graphql } from '../lib/api';
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from '../components/ui/Card';
import { Badge } from '../components/ui/Badge';
import { Button } from '../components/ui/Button';
import { Table, TableHeader, TableBody, TableRow, TableHead, TableCell } from '../components/ui/Table';

export default function CRMDashboard() {
  const [customers, setCustomers] = useState<any[]>([]);
  const [opportunities, setOpportunities] = useState<any[]>([]);
  const [kpis, setKpis] = useState({ customers: 0, opportunities: 0, won: 0 });
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const fetchData = async () => {
    setLoading(true);
    try {
      const custData = await graphql(`query { customer_list { id name email phone } }`);
      const custList = custData.customer_list || [];
      setCustomers(custList.slice(0, 5));
      setKpis(prev => ({ ...prev, customers: custList.length }));

      const oppData = await graphql(`query { opportunity_list { id name stage amount } }`);
      const oppList = oppData.opportunity_list || [];
      setOpportunities(oppList.slice(0, 5));
      const won = oppList.filter((o: any) => o.stage === 'closed_won').length;
      setKpis(prev => ({ ...prev, opportunities: oppList.length, won }));
    } catch (err) {
      setError('Using demo data. Real CRM tables may be empty.');
      setCustomers([{ id: '1', name: 'Acme Corp', email: 'contact@acme.com', phone: '555-1234' }]);
      setOpportunities([{ id: '1', name: 'Big Deal', stage: 'negotiation', amount: 50000 }]);
      setKpis({ customers: 3, opportunities: 2, won: 1 });
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => { fetchData(); }, []);

  if (loading) return <div className="flex justify-center items-center h-96">Loading CRM…</div>;

  return (
    <div className="p-6 space-y-6 bg-gray-50 min-h-screen">
      <div className="flex justify-between items-center">
        <div><h1 className="text-3xl font-bold">Customer Relationship Management</h1><p className="text-gray-500">Leads, opportunities & accounts</p></div>
        <Button onClick={fetchData} variant="outline" className="gap-2"><RefreshCw className="w-4 h-4" /> Refresh</Button>
      </div>
      {error && <div className="bg-yellow-50 p-3 rounded text-yellow-800">{error}</div>}
      <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-4">
        <Card><CardHeader className="pb-2"><CardTitle className="text-sm">Total Customers</CardTitle></CardHeader><CardContent><div className="text-2xl font-bold">{kpis.customers}</div></CardContent></Card>
        <Card><CardHeader className="pb-2"><CardTitle className="text-sm">Open Opportunities</CardTitle></CardHeader><CardContent><div className="text-2xl font-bold">{kpis.opportunities}</div></CardContent></Card>
        <Card><CardHeader className="pb-2"><CardTitle className="text-sm">Won Deals</CardTitle></CardHeader><CardContent><div className="text-2xl font-bold">{kpis.won}</div></CardContent></Card>
        <Card><CardHeader className="pb-2"><CardTitle className="text-sm">Pipeline Value</CardTitle></CardHeader><CardContent><div className="text-2xl font-bold">${opportunities.reduce((s,o)=>s+(o.amount||0),0).toLocaleString()}</div></CardContent></Card>
      </div>
      <div className="grid md:grid-cols-2 gap-4">
        <Card><CardHeader><CardTitle>Recent Customers</CardTitle></CardHeader><CardContent><Table><TableHeader><TableRow><TableHead>Name</TableHead><TableHead>Email</TableHead></TableRow></TableHeader><TableBody>{customers.map(c=><TableRow key={c.id}><TableCell>{c.name}</TableCell><TableCell>{c.email}</TableCell></TableRow>)}</TableBody></Table></CardContent></Card>
        <Card><CardHeader><CardTitle>Open Opportunities</CardTitle></CardHeader><CardContent><Table><TableHeader><TableRow><TableHead>Deal</TableHead><TableHead>Stage</TableHead><TableHead>Amount</TableHead></TableRow></TableHeader><TableBody>{opportunities.map(o=><TableRow key={o.id}><TableCell>{o.name}</TableCell><TableCell><Badge variant={o.stage==='closed_won'?'success':'default'}>{o.stage}</Badge></TableCell><TableCell>${o.amount?.toLocaleString()}</TableCell></TableRow>)}</TableBody></Table></CardContent></Card>
      </div>
    </div>
  );
}
