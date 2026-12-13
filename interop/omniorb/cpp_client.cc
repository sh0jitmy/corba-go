// Copyright 2026- The corba-go Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

#include "interop.hh"

#include <cmath>
#include <cstdlib>
#include <cstring>
#include <iostream>
#include <string>

static void fail(const std::string& msg) {
    std::cerr << "FAIL: " << msg << std::endl;
    std::exit(1);
}

int main(int argc, char** argv) {
    try {
        CORBA::ORB_var orb = CORBA::ORB_init(argc, argv);
        if (argc < 2) {
            std::cerr << "Usage: cpp_client <IOR>" << std::endl;
            return 2;
        }

        CORBA::Object_var obj = orb->string_to_object(argv[1]);
        Interop::Service_var svc = Interop::Service::_narrow(obj);
        if (CORBA::is_nil(svc)) {
            fail("Failed to narrow object reference to Interop::Service");
        }

        if (svc->_non_existent()) {
            fail("_non_existent() returned true");
        }

        CORBA::Long res_add = svc->Add(10, 20);
        if (res_add != 30) {
            fail("Add(10, 20) returned " + std::to_string(res_add));
        }

        CORBA::LongLong res_add64 = svc->Add64(1000000000000LL, 2345678901234LL);
        if (res_add64 != 3345678901234LL) {
            fail("Add64 mismatch: " + std::to_string(res_add64));
        }

        CORBA::Double res_mul = svc->Multiply(3.5, 4.0);
        if (std::fabs(res_mul - 14.0) > 1e-9) {
            fail("Multiply(3.5, 4.0) returned " + std::to_string(res_mul));
        }

        CORBA::String_var res_echo = svc->Echo("Hello from omniORB C++");
        if (std::string(res_echo.in()) != "Echo: Hello from omniORB C++") {
            fail(std::string("Echo mismatch: ") + res_echo.in());
        }

        Interop::Record rec_in;
        rec_in.id = 42;
        rec_in.score = 98.5;
        rec_in.name = CORBA::string_dup("corba-go");
        rec_in.status = Interop::WARN;

        Interop::Record_var rec_out = svc->EchoRecord(rec_in);
        if (rec_out->id != 42 ||
            std::fabs(rec_out->score - 98.5) > 1e-9 ||
            std::string(rec_out->name.in()) != "corba-go" ||
            rec_out->status != Interop::WARN) {
            fail("EchoRecord field mismatch");
        }

        Interop::LongSeq seq_in;
        seq_in.length(5);
        for (CORBA::ULong i = 0; i < 5; ++i) {
            seq_in[i] = static_cast<CORBA::Long>(i + 1);
        }
        Interop::LongSeq_var seq_out = svc->ReverseSeq(seq_in);
        if (seq_out->length() != 5) {
            fail("ReverseSeq length mismatch");
        }
        for (CORBA::ULong i = 0; i < 5; ++i) {
            if ((*seq_out)[i] != static_cast<CORBA::Long>(5 - i)) {
                fail("ReverseSeq element mismatch at index " + std::to_string(i));
            }
        }

        bool caught_sys_ex = false;
        try {
            svc->TriggerError("intentional-test-error");
        } catch (const CORBA::SystemException& ex) {
            caught_sys_ex = true;
            std::cout << "Verified CORBA SystemException from corba-go: "
                      << ex._name() << std::endl;
        }
        if (!caught_sys_ex) {
            fail("Expected CORBA::SystemException from TriggerError");
        }

        orb->destroy();
        std::cout << "PASS: omniORB C++ Client -> corba-go Server interop succeeded" << std::endl;
        return 0;
    } catch (const CORBA::Exception& ex) {
        std::cerr << "CORBA Exception: " << ex._name() << std::endl;
        return 1;
    }
}
