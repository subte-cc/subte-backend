FROM debian:bookworm-slim

RUN apt-get update && \
    apt-get install -y --no-install-recommends pdns-server pdns-backend-pgsql && \
    rm -rf /var/lib/apt/lists/*

EXPOSE 53/udp 53/tcp

CMD sh -c "pdns_server \
  --daemon=no \
  --local-address=0.0.0.0 \
  --launch=gpgsql \
  --gpgsql-dnssec=no \
  --gpgsql-extra-connection-parameters=\"options='-c search_path=pdns,public'\" \
  --gpgsql-host=$PDNS_gpgsql_host \
  --gpgsql-dbname=$PDNS_gpgsql_dbname \
  --gpgsql-user=$PDNS_gpgsql_user \
  --gpgsql-password=$PDNS_gpgsql_password \
  --api=yes \
  --api-key=$PDNS_api_key \
  --webserver=yes \
  --webserver-address=127.0.0.1 \
  --webserver-port=8081 \
  --webserver-allow-from=127.0.0.1"
