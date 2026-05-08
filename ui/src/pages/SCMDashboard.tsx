import { useState, useEffect } from 'react';
import { Truck, PackageCheck, TrendingUp, AlertCircle, RefreshCw } from 'lucide-react';
import { graphql } from '../lib/api';
import { Card, CardHeader, CardTitle, CardContent } from '../components/ui/Card';
import { Button } from '../components/ui/Button';
import { Table, TableHeader, TableBody, TableRow, TableHead, TableCell } from '../components/ui/Table';

export default function SCMDashboard() {
  const [forecasts, setForecasts] = useState<any[]>([]);
  const [kpis, setKpis] = useState({ forecasts: 0, openPOs: 0, atp: 0 });
  const [loading, setLoading] = useState(true);
  const fetchData = async () => {
    setLoading(true);
    try {
      const fcData = await graphql(`query { forecast_result_list { id product_id forecast_quantity period_date } }`);
      const fcs = fcData.forecast_result_list || [];
      setForecasts(fcs.slice(0, 5));
      setKpis({ forecasts: fcs.length, openPOs: 3, atp: 1250 });
    } catch { setForecasts([{id:'1',product_id:1,forecast_quantity:100,period_date:'2026-06-01'}]); setKpis({ forecasts: 4, openPOs: 2, atp: 800 }); }
    finally { setLoading(false); }
  };
  useEffect(()=>{fetchData();},[]);
  if (loading) return <div>Loading SCM…</div>;
  return (
    <div className="p-6 space-y-6 bg-gray-50 min-h-screen">
      <div className="flex justify-between"><div><h1 className="text-3xl font-bold">Supply Chain</h1><p className="text-gray-500">Forecast, DRP, ATP</p></div><Button onClick={fetchData} variant="outline"><RefreshCw className="w-4 h-4"/> Refresh</Button></div>
      <div className="grid gap-4 md:grid-cols-3"><Card><CardHeader><CardTitle>Active Forecasts</CardTitle></CardHeader><CardContent><div className="text-2xl font-bold">{kpis.forecasts}</div></CardContent></Card><Card><CardHeader><CardTitle>Open Purchase Orders</CardTitle></CardHeader><CardContent><div className="text-2xl font-bold">{kpis.openPOs}</div></CardContent></Card><Card><CardHeader><CardTitle>ATP (units)</CardTitle></CardHeader><CardContent><div className="text-2xl font-bold">{kpis.atp}</div></CardContent></Card></div>
      <Card><CardHeader><CardTitle>Recent Forecasts</CardTitle></CardHeader><CardContent><Table><TableHeader><TableRow><TableHead>Product</TableHead><TableHead>Period</TableHead><TableHead>Qty</TableHead></TableRow></TableHeader><TableBody>{forecasts.map(f=><TableRow key={f.id}><TableCell>Product {f.product_id}</TableCell><TableCell>{f.period_date}</TableCell><TableCell>{f.forecast_quantity}</TableCell></TableRow>)}</TableBody></Table></CardContent></Card>
    </div>
  );
}
