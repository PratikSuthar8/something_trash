class Context:
    def __init__(self, record, env, user, tenant):
        self.record = record
        self.env = env
        self.user = user
        self.tenant = tenant

    def add_error(self, message):
        pass

    def next(self):
        pass
