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

#include <omniORB4/CORBA.h>

#include <iostream>
#include <string>

static bool verify_service_ior(CORBA::ORB_ptr orb, const std::string& name, const std::string& ior) {
    CORBA::Object_var obj = orb->string_to_object(ior.c_str());
    if (CORBA::is_nil(obj)) {
        std::cerr << "FAIL: " << name << ": string_to_object returned nil" << std::endl;
        return false;
    }
    if (obj->_non_existent()) {
        std::cerr << "FAIL: " << name << ": _non_existent() returned true" << std::endl;
        return false;
    }
    std::cout << "PASS: omniORB C++ -> corba-go " << name
              << " IIOP connectivity (_non_existent=false)" << std::endl;
    return true;
}

int main(int argc, char** argv) {
    try {
        CORBA::ORB_var orb = CORBA::ORB_init(argc, argv);

        std::string naming_ior;
        std::string event_ior;
        for (int i = 1; i + 1 < argc; ++i) {
            std::string arg = argv[i];
            if (arg == "--naming-ior") {
                naming_ior = argv[i + 1];
            } else if (arg == "--event-ior") {
                event_ior = argv[i + 1];
            }
        }
        if (naming_ior.empty() || event_ior.empty()) {
            std::cerr << "Usage: cpp_services_check --naming-ior <IOR> --event-ior <IOR>" << std::endl;
            return 2;
        }

        bool ok = verify_service_ior(orb.in(), "naming-service", naming_ior) &&
                  verify_service_ior(orb.in(), "event-service", event_ior);

        orb->destroy();
        return ok ? 0 : 1;
    } catch (const CORBA::Exception& ex) {
        std::cerr << "CORBA Exception: " << ex._name() << std::endl;
        return 1;
    }
}
