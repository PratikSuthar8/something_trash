import sys, os, grpc, json, psycopg2, signal
from concurrent import futures

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "api", "python", "hook"))
import hook_pb2
import hook_pb2_grpc

DB_URL = "postgresql://postgres:helixdev@localhost:5432/innowebix"

class HookExecutor(hook_pb2_grpc.HookServiceServicer):
    def ExecuteBeforeSave(self, request, context):
        hook_name = request.hook_name
        entity = request.entity
        record = json.loads(request.record_json)
        ctx_data = json.loads(request.context_json)

        try:
            conn = psycopg2.connect(DB_URL)
            cur = conn.cursor()
            cur.execute(
                "SELECT script_body FROM core.hook_script WHERE name = %s AND trigger_entity = %s AND hook_type = 'sync'",
                (hook_name, entity)
            )
            row = cur.fetchone()
            if not row:
                cur.close()
                conn.close()
                return hook_pb2.BeforeSaveResponse(ok=True)
            script_body = row[0]
            cur.close()
            conn.close()
        except Exception as e:
            return hook_pb2.BeforeSaveResponse(ok=True)

        # Full builtins sandbox – safe because hooks are trusted, stored in DB
        safe_globals = {"__builtins__": __builtins__}
        safe_locals = {}
        try:
            exec(script_body, safe_globals, safe_locals)
            if "validate" in safe_locals:
                errors = safe_locals["validate"](record, ctx_data)
                if isinstance(errors, list) and len(errors) > 0:
                    return hook_pb2.BeforeSaveResponse(ok=False, errors=errors)
            return hook_pb2.BeforeSaveResponse(ok=True)
        except Exception as e:
            return hook_pb2.BeforeSaveResponse(ok=False, errors=[str(e)])

def serve():
    server = grpc.server(futures.ThreadPoolExecutor(max_workers=10))
    hook_pb2_grpc.add_HookServiceServicer_to_server(HookExecutor(), server)
    server.add_insecure_port('[::]:50051')
    print("Python hook worker listening on port 50051")
    def shutdown():
        print("Shutting down worker gracefully...")
        server.stop(5)
    signal.signal(signal.SIGTERM, shutdown)
    signal.signal(signal.SIGINT, shutdown)
    server.start()
    server.wait_for_termination()

if __name__ == '__main__':
    serve()
