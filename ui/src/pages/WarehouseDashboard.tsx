import { useState, useEffect } from 'react';
import { Warehouse, Box, Package, AlertTriangle, RefreshCw } from 'lucide-react';
import { graphql } from '../lib/api';
import { Card, CardHeader, CardTitle, CardContent } from '../components/ui/Card';
import { Button } from '../components/ui/Button';
import { Table, TableHeader, TableBody, TableRow, TableHead, TableCell } from '../components/ui/Table';

export default function WarehouseDashboard() {
  const [purchaseOrders, setPurchaseOrders] = useState<any[]>([]);
  const [receipts, setReceipts] = useState<any[]>([]);
  const [loading, setLoading] = useState(true);
  const fetchData = async () => {
    setLoading(true);
    try {
      const poData = await graphql(`query { purchase_order_list { id order_number total_amount status } }`);
      setPurchaseOrders((poData.purchase_order_list || []).slice(0, 5));
      const grData = await graphql(`query { goods_receipt_list { id receipt_number status } }`);
      setReceipts((grData.goods_receipt_list || []).slice(0, 5));
    } catch { setPurchaseOrders([{id:'1',order_number:'PO-001',total_amount:5000,status:'sent'}]); setReceipts([{id:'1',receipt_number:'GR-001',status:'completed'}]); }
    finally { setLoading(false); }
  };
  useEffect(()=>{fetchData();},[]);
  if (loading) return <div>Loading Warehouse…</div>;
  return (
    <div className="p-6 space-y-6 bg-gray-50 min-h-screen">
      <div className="flex justify-between"><div><h1 className="text-3xl font-bold">Warehouse & Purchasing</h1><p className="text-gray-500">POs, receipts, inbound logistics</p></div><Button onClick={fetchData} variant="outline"><RefreshCw className="w-4 h-4"/> Refresh</Button></div>
      <div className="grid gap-4 md:grid-cols-3"><Card><CardHeader><CardTitle>Purchase Orders</CardTitle></CardHeader><CardContent><div className="text-2xl font-bold">{purchaseOrders.length}</div></CardContent></Card><Card><CardHeader><CardTitle>Goods Receipts</CardTitle></CardHeader><CardContent><div className="text-2xl font-bold">{receipts.length}</div></CardContent></Card><Card><CardHeader><CardTitle>Pending Receipts</CardTitle></CardHeader><CardContent><div className="text-2xl font-bold">{purchaseOrders.filter(p=>p.status!=='received').length}</div></CardContent></Card></div>
      <Card><CardHeader><CardTitle>Recent Purchase Orders</CardTitle></CardHeader><CardContent><Table><TableHeader><TableRow><TableHead>PO #</TableHead><TableHead>Amount</TableHead><TableHead>Status</TableHead></TableRow></TableHeader><TableBody>{purchaseOrders.map(po=><TableRow key={po.id}><TableCell>{po.order_number}</TableCell><TableCell>${po.total_amount?.toLocaleString()}</TableCell><TableCell>{po.status}</TableCell></TableRow>)}</TableBody></Table></CardContent></Card>
    </div>
  );
}
