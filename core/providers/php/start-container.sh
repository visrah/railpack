#!/bin/bash

set -e

# Start the FrankenPHP server
# exec replaces bash, so the server receives stop signals directly
exec docker-php-entrypoint --config /Caddyfile --adapter caddyfile 2>&1
