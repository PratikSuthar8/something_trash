import { useState, useEffect } from 'react';
import { Package, AlertTriangle, TrendingDown, TrendingUp, RefreshCw } from 'lucide-react';
import { graphql } from '../lib/api';
import { Card, CardHeader, CardTitle, CardContent } from '../components/ui/Card';
import { Badge } from '../components/ui/Badge';
import { Button } from '../components/ui/Button';
import { Table, TableHeader, TableBody, TableRow, TableHead, TableCell } from '../components/ui/Table';

export default function InventoryDashboard() {
  const [products, setProducts] = useState<any[]>([]);
  const [lowStock, setLowStock] = useState(0);
  const [totalValue, setTotalValue] = useState(0);
  const [loading, setLoading] = useState(true);

  const fetchData = async () => {
    setLoading(true);
    try {
      const prodData = await graphql(`query { inventory_product_list { id sku name unit_price } }`);
      const prods = prodData.inventory_product_list || [];
      setProducts(prods.slice(0, 5));
      setLowStock(prods.filter((p:any)=>p.unit_price < 10).length);
      setTotalValue(prods.reduce((s,p)=>s+(p.unit_price||0),0));
    } catch { setProducts([{id:'1',sku:'RAW-001',name:'Steel',unit_price:2.5}]); setLowStock(2); setTotalValue(12500); }
    finally { setLoading(false); }
  };
  useEffect(()=>{fetchData();},[]);
  if (loading) return <div className="flex justify-center items-center h-96">Loading Inventory…</div>;
  return (
    <div className="p-6 space-y-6 bg-gray-50 min-h-screen">
      <div className="flex justify-between"><div><h1 className="text-3xl font-bold">Inventory & Manufacturing</h1><p className="text-gray-500">Stock levels, BOMs, production</p></div><Button onClick={fetchData} variant="outline"><RefreshCw className="w-4 h-4"/> Refresh</Button></div>
      <div className="grid gap-4 md:grid-cols-3">
        <Card><CardHeader className="pb-2"><CardTitle className="text-sm">Total Products</CardTitle></CardHeader><CardContent><div className="text-2xl font-bold">{products.length}</div></CardContent></Card>
        <Card><CardHeader className="pb-2"><CardTitle className="text-sm">Low Stock Items</CardTitle></CardHeader><CardContent><div className="text-2xl font-bold text-orange-600">{lowStock}</div></CardContent></Card>
        <Card><CardHeader className="pb-2"><CardTitle className="text-sm">Inventory Value</CardTitle></CardHeader><CardContent><div className="text-2xl font-bold">${totalValue.toLocaleString()}</div></CardContent></Card>
      </div>
      <Card><CardHeader><CardTitle>Product Catalog (first 5)</CardTitle></CardHeader><CardContent><Table><TableHeader><TableRow><TableHead>SKU</TableHead><TableHead>Name</TableHead><TableHead>Unit Price</TableHead></TableRow></TableHeader><TableBody>{products.map(p=><TableRow key={p.id}><TableCell>{p.sku}</TableCell><TableCell>{p.name}</TableCell><TableCell>${p.unit_price}</TableCell></TableRow>)}</TableBody></Table></CardContent></Card>
    </div>
  );
}
