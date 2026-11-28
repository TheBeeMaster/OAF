"""Minimal example package."""


def greet(name: str) -> str:
    """Return a greeting, rejecting empty names."""
    if not name.strip():
        raise ValueError("name must not be empty")
    return f"Hello, {name.strip()}!"
