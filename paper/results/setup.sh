#!/bin/sh
# Clones every analysed project at its pinned commit into .work/src and builds
# the gohesion CLI from this repository into .work/gohesion.
set -eu
cd "$(dirname "$0")"
mkdir -p .work/src

fetch() { # name, github repo, commit
	if [ ! -d ".work/src/$1" ]; then
		git clone -q --filter=blob:none --no-checkout "https://github.com/$2.git" ".work/src/$1"
	fi
	git -C ".work/src/$1" checkout -q "$3"
	echo "$1 $(git -C ".work/src/$1" rev-parse HEAD)"
}

fetch immich     immich-app/immich      9fb8ce76f51f86d7d84e876dc7628e8fc3f00278 &
fetch open-webui open-webui/open-webui  8f8ff29b4c6e869049ccc915b2d73ab5ff3f03d4 &
fetch xmonad     xmonad/xmonad          7d51cb02f257663a65ec8a48a14af98ba66a9f65 &
fetch aeson      haskell/aeson          42190167dbe120578a06d67b13b4d96991b34e01 &
fetch megaparsec mrkkrp/megaparsec      1ccb703fbc227f5bdbd3d4575a576af07ddf3a7e &
fetch shellcheck koalaman/shellcheck    919d37c4d77a7ce16cfc76ebdd781dd6e8081fa5 &
fetch zod        colinhacks/zod         77e72ec29ed70d87ac0a5a3b0b25b0ce3bc0e6c3 &
fetch rxjs       ReactiveX/rxjs         54796b38a57e6309f9861e174737479bb3f63f61 &
fetch typeorm    typeorm/typeorm        5bdc67882dee5a02d975d5ed140c9c3f91661116 &
fetch create-t3-app t3-oss/create-t3-app 4709861f7e67a15564c0460c13e7b4b6cfcae40d &
wait

(cd ../.. && go build -o paper/results/.work/gohesion .)
# TypeScript compiler (the version zod uses), needed only by experiments d and d2.
mkdir -p .work/npm
[ -d .work/npm/node_modules/typescript ] || (cd .work/npm && npm init -y >/dev/null &&
	npm install --ignore-scripts --no-audit --no-fund --save-exact typescript@5.5.4 >/dev/null)

echo "gohesion built with $(go version)"
