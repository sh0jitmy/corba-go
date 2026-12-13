#!/usr/bin/env python3
"""Python 3 omniORB client verifying interoperability against corba-go server."""
import math
import sys
from omniORB import CORBA
import Interop


def main():
    if len(sys.argv) < 2:
        print("Usage: py_client.py <IOR>", file=sys.stderr)
        sys.exit(2)

    ior = sys.argv[1].strip()
    orb = CORBA.ORB_init(sys.argv, CORBA.ORB_ID)
    obj = orb.string_to_object(ior)
    svc = obj._narrow(Interop.Service)
    if svc is None:
        raise RuntimeError("Failed to narrow object reference to Interop.Service")

    assert not svc._non_existent(), "_non_existent should return False"

    res_add = svc.Add(10, 20)
    assert res_add == 30, f"Add(10, 20) = {res_add}, expected 30"

    res_add64 = svc.Add64(1_000_000_000_000, 2_345_678_901_234)
    assert res_add64 == 3_345_678_901_234, f"Add64 mismatch: {res_add64}"

    res_mul = svc.Multiply(3.5, 4.0)
    assert math.isclose(res_mul, 14.0, rel_tol=1e-9), f"Multiply mismatch: {res_mul}"

    res_echo = svc.Echo("Hello from omniORB Python3")
    assert res_echo == "Echo: Hello from omniORB Python3", f"Echo mismatch: {res_echo!r}"

    rec_in = Interop.Record(id=42, score=98.5, name="corba-go", status=Interop.WARN)
    rec_out = svc.EchoRecord(rec_in)
    assert rec_out.id == 42, f"Record.id mismatch: {rec_out.id}"
    assert math.isclose(rec_out.score, 98.5, rel_tol=1e-9), f"Record.score mismatch: {rec_out.score}"
    assert rec_out.name == "corba-go", f"Record.name mismatch: {rec_out.name!r}"
    assert rec_out.status == Interop.WARN, f"Record.status mismatch: {rec_out.status}"

    seq_out = svc.ReverseSeq([1, 2, 3, 4, 5])
    assert seq_out == [5, 4, 3, 2, 1], f"ReverseSeq mismatch: {seq_out}"

    # Verify CORBA SystemException is returned cleanly without hanging
    try:
        svc.TriggerError("intentional-test-error")
        raise AssertionError("Expected CORBA.SystemException from TriggerError")
    except CORBA.SystemException as exc:
        print(f"Verified CORBA SystemException from corba-go: {exc}")

    orb.destroy()
    print("PASS: omniORB Client -> corba-go Server interop succeeded")


if __name__ == "__main__":
    main()
