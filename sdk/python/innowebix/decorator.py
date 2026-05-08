import functools

def hook(event_name, version=1):
    def decorator(func):
        @functools.wraps(func)
        def wrapper(*args, **kwargs):
            return func(*args, **kwargs)
        wrapper._innowebix_hook = True
        wrapper._innowebix_event = event_name
        wrapper._innowebix_version = version
        return wrapper
    return decorator
