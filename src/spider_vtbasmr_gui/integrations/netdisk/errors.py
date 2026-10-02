"""Errors distinguish authentication recovery from failed remote operations."""


class NetdiskGatewayError(RuntimeError):
    """An HTTP request or netdisk operation failed."""


class NetdiskAuthenticationError(NetdiskGatewayError):
    """The NAS or netdisk session requires authentication."""


class NetdiskConnectionError(NetdiskGatewayError):
    """The NAS is unavailable; logging in again will not fix the connection."""
