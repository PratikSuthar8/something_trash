# Multi‑Node Deployment
- Run multiple `innowebix dev` behind a load balancer (HAProxy, Nginx, etc.).
- All instances share the same PostgreSQL and NATS.
- No sticky sessions needed – the kernel is stateless.
- Use Redis for cache invalidation across nodes.
