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

#include <csignal>
#include <fstream>
#include <iostream>
#include <string>

static CORBA::ORB_ptr g_orb = CORBA::ORB::_nil();

static void handle_signal(int) {
    if (!CORBA::is_nil(g_orb)) {
        g_orb->shutdown(false);
    }
}

class ServiceImpl : public POA_Interop::Service {
public:
    CORBA::Long Add(CORBA::Long a, CORBA::Long b) override {
        return a + b;
    }

    CORBA::LongLong Add64(CORBA::LongLong a, CORBA::LongLong b) override {
        return a + b;
    }

    CORBA::Double Multiply(CORBA::Double x, CORBA::Double y) override {
        return x * y;
    }

    char* Echo(const char* msg) override {
        std::string out = std::string("Echo: ") + (msg ? msg : "");
        return CORBA::string_dup(out.c_str());
    }

    Interop::Record* EchoRecord(const Interop::Record& rec) override {
        Interop::Record* out = new Interop::Record();
        out->id = rec.id;
        out->score = rec.score;
        out->name = CORBA::string_dup(rec.name.in());
        out->status = rec.status;
        return out;
    }

    Interop::LongSeq* ReverseSeq(const Interop::LongSeq& nums) override {
        CORBA::ULong n = nums.length();
        Interop::LongSeq* out = new Interop::LongSeq();
        out->length(n);
        for (CORBA::ULong i = 0; i < n; ++i) {
            (*out)[i] = nums[n - 1 - i];
        }
        return out;
    }

    void TriggerError(const char*) override {
        throw CORBA::BAD_PARAM(0, CORBA::COMPLETED_NO);
    }
};

int main(int argc, char** argv) {
    try {
        CORBA::ORB_var orb = CORBA::ORB_init(argc, argv);
        g_orb = orb.in();

        std::string ior_file;
        for (int i = 1; i + 1 < argc; ++i) {
            if (std::string(argv[i]) == "--ior-file") {
                ior_file = argv[i + 1];
            }
        }
        if (ior_file.empty()) {
            std::cerr << "Usage: cpp_server --ior-file <path> [-ORBendPoint ...]" << std::endl;
            return 2;
        }

        CORBA::Object_var poa_obj = orb->resolve_initial_references("RootPOA");
        PortableServer::POA_var poa = PortableServer::POA::_narrow(poa_obj);
        PortableServer::POAManager_var pman = poa->the_POAManager();

        ServiceImpl* servant = new ServiceImpl();
        PortableServer::ObjectId_var oid = poa->activate_object(servant);
        CORBA::Object_var ref = poa->id_to_reference(oid);
        servant->_remove_ref();

        pman->activate();

        CORBA::String_var ior = orb->object_to_string(ref);
        std::ofstream ofs(ior_file);
        ofs << ior.in() << std::endl;
        ofs.close();

        std::signal(SIGTERM, handle_signal);
        std::signal(SIGINT, handle_signal);

        orb->run();
        g_orb = CORBA::ORB::_nil();
        orb->destroy();
        return 0;
    } catch (const CORBA::Exception& ex) {
        std::cerr << "CORBA Exception: " << ex._name() << std::endl;
        return 1;
    }
}
