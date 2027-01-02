#!/bin/bash -xe

DIR=$( cd "$( dirname "${BASH_SOURCE[0]}" )" && pwd )
OUT=${DIR}/../../build/snap/web

cd "${DIR}"
"${DIR}/../npm.sh" install
npm update browserslist
npm run test
npm run lint
npm run build

mkdir -p "${OUT}"
cp -r dist "${OUT}/platform"
