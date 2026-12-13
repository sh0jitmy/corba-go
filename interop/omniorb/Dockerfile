FROM ubuntu:24.04
ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    curl \
    g++ \
    omniorb \
    omniorb-nameserver \
    omniidl \
    libomniorb4-dev \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY interop/omniorb/interop.idl /app/interop.idl
COPY interop/omniorb/cpp_client.cc /app/cpp_client.cc
COPY interop/omniorb/cpp_server.cc /app/cpp_server.cc
COPY interop/omniorb/cpp_services_check.cc /app/cpp_services_check.cc
COPY interop/omniorb/run_interop.sh /app/run_interop.sh
COPY bin/interop/ /app/bin/

RUN omniidl -bcxx /app/interop.idl \
    && g++ -O2 -Wall -Wextra /app/cpp_client.cc /app/interopSK.cc -o /app/cpp_client -lomniORB4 -lomnithread \
    && g++ -O2 -Wall -Wextra /app/cpp_server.cc /app/interopSK.cc -o /app/cpp_server -lomniORB4 -lomnithread \
    && g++ -O2 -Wall -Wextra /app/cpp_services_check.cc -o /app/cpp_services_check -lomniORB4 -lomnithread \
    && chmod +x /app/run_interop.sh

ENTRYPOINT ["/app/run_interop.sh"]
