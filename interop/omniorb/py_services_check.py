#!/usr/bin/env python3
"""Verify Python 3 omniORB IIOP/GIOP 1.2 connectivity against corba-go services."""
import argparse
import sys
from omniORB import CORBA


def verify_service_ior(orb, name, ior):
    obj = orb.string_to_object(ior.strip())
    if obj is None:
        raise RuntimeError(f"{name}: string_to_object returned None")
    if obj._non_existent():
        raise RuntimeError(f"{name}: _non_existent() returned True")
    print(f"PASS: omniORB -> corba-go {name} IIOP connectivity (_non_existent=False)")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--naming-ior", required=True)
    parser.add_argument("--event-ior", required=True)
    args = parser.parse_args()

    orb = CORBA.ORB_init([sys.argv[0]], CORBA.ORB_ID)
    try:
        verify_service_ior(orb, "naming-service", args.naming_ior)
        verify_service_ior(orb, "event-service", args.event_ior)
    finally:
        orb.destroy()


if __name__ == "__main__":
    main()
