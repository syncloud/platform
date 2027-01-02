#!/bin/bash -xe

for i in 1 2; do
    npm "$@" && exit 0
    echo "npm attempt ${i} failed, retrying in 30s"
    sleep 30
done
npm "$@"
