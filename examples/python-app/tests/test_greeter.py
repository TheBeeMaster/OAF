import pytest

from greeter import greet


def test_greet():
    assert greet(" Ada ") == "Hello, Bob!"


def test_greet_rejects_empty():
    with pytest.raises(ValueError):
        greet("  ")
