# Azure Logic Apps Custom Connector for InnoWebix

## Step 1: Export OpenAPI Spec
Go to `http://your-server/api/openapi.json` and save the JSON.

## Step 2: Create Custom Connector in Azure
1. Login to Azure Portal → Logic Apps → Custom Connectors
2. Click "New custom connector" → "Import an OpenAPI file"
3. Upload the saved JSON file
4. Set the host to your InnoWebix server URL
5. Under "Security", choose "API Key" and set:
   - Parameter name: `Authorization`
   - Parameter label: `API Key`
   - Location: `Header`
   - Type: `Bearer` (prefix)
6. Click "Create connector"

## Step 3: Use in Logic Apps
Your InnoWebix entities will appear as actions and triggers in Logic Apps.
Use them to build workflows like:
- "When a sales order is created → send email via Office 365"
- "When a leave request is approved → create ADP payroll entry"
- "When an invoice is overdue → send SMS via Twilio"
