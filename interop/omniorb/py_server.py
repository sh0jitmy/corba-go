#!/usr/bin/env python3
"""Python 3 omniORB server for testing corba-go Client -> omniORB Server interop."""
import argparse
import signal
import sys
from omniORB import CORBA
import Interop
import Interop__POA


class ServiceImpl(Interop__POA.Service):
    def Add(self, a, b):
        return a + b

    def Add64(self, a, b):
        return a + b

    def Multiply(self, x, y):
        return x * y

    def Echo(self, msg):
        return f"Echo: {msg}"

    def EchoRecord(self, rec):
        return Interop.Record(rec.id, rec.score, rec.name, rec.status)

    def ReverseSeq(self, nums):
        return list(reversed(nums))

    def TriggerError(self, reason):
        raise CORBA.BAD_PARAM(0, CORBA.COMPLETED_NO)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--ior-file", required=True, help="Path to write server IOR")
    args, remaining = parser.parse_known_args()

    orb = CORBA.ORB_init(
        [sys.argv[0], "-ORBendPoint", "giop:tcp:127.0.0.1:0"] + remaining,
        CORBA.ORB_ID,
    )
    poa = orb.resolve_initial_references("RootPOA")
    servant = ServiceImpl()
    obj = servant._this()
    ior = orb.object_to_string(obj)

    poa._get_the_POAManager().activate()

    with open(args.ior_file, "w", encoding="utf-8") as f:
        f.write(ior + "\n")

    def handle_signal(_signum, _frame):
        orb.shutdown(False)

    signal.signal(signal.SIGTERM, handle_signal)
    signal.signal(signal.SIGINT, handle_signal)

    orb.run()
    orb.destroy()


if __name__ == "__main__":
    main()
