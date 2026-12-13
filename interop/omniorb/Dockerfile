FROM ubuntu:24.04
ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    curl \
    python3 \
    python3-omniorb \
    omniorb \
    omniorb-nameserver \
    omniidl \
    omniidl-python3 \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY interop/omniorb/interop.idl /app/interop.idl
COPY interop/omniorb/py_client.py /app/py_client.py
COPY interop/omniorb/py_server.py /app/py_server.py
COPY interop/omniorb/py_services_check.py /app/py_services_check.py
COPY interop/omniorb/run_interop.sh /app/run_interop.sh
COPY bin/interop/ /app/bin/

RUN omniidl -bpython /app/interop.idl && chmod +x /app/run_interop.sh

ENTRYPOINT ["/app/run_interop.sh"]
