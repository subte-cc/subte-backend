FROM postgres:16

RUN apt-get update && apt-get install -y --no-install-recommends openssl && \
    rm -rf /var/lib/apt/lists/* && \
    openssl req -new -x509 -days 3650 -nodes \
        -subj "/CN=subte-db" \
        -keyout /etc/ssl/private/pg-server.key \
        -out /etc/ssl/certs/pg-server.crt && \
    chown postgres:postgres /etc/ssl/private/pg-server.key /etc/ssl/certs/pg-server.crt && \
    chmod 600 /etc/ssl/private/pg-server.key

COPY ./init-db.sql /docker-entrypoint-initdb.d/

CMD ["postgres", \
     "-c", "ssl=on", \
     "-c", "ssl_cert_file=/etc/ssl/certs/pg-server.crt", \
     "-c", "ssl_key_file=/etc/ssl/private/pg-server.key"]